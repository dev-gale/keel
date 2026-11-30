package aiintegration

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strings"

	"keel/server/internal/modules/basic/audit"
	"keel/server/internal/modules/basic/dictionary"
	"keel/server/internal/modules/system/user"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
	"keel/server/internal/shared/pagination"
	"keel/server/internal/shared/response"
	"keel/server/internal/shared/validate"
)

type ToolServices struct {
	Users      *user.Service
	Audit      *audit.Service
	Dictionary *dictionary.Service
	Skills     Skills
	Scope      *datascope.Resolver
	Readiness  func(context.Context) any
	Authorize  func(context.Context, string, string) error
}

type tool struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	InputSchema schema `json:"inputSchema"`
	Annotations struct {
		ReadOnlyHint bool `json:"readOnlyHint"`
	} `json:"annotations"`
	permission string
	call       func(context.Context, json.RawMessage) (any, error)
}

type schema struct {
	Type                 string                    `json:"type"`
	Properties           map[string]map[string]any `json:"properties"`
	Required             []string                  `json:"required,omitempty"`
	AdditionalProperties bool                      `json:"additionalProperties"`
}

func makeTool[T any](name, description, permission string, properties map[string]map[string]any, required []string, call func(context.Context, T) (any, error)) tool {
	if properties == nil {
		properties = map[string]map[string]any{}
	}
	t := tool{Name: name, Description: description, permission: permission, InputSchema: schema{
		Type: "object", Properties: properties, Required: required,
	}}
	t.Annotations.ReadOnlyHint = true
	t.call = func(ctx context.Context, raw json.RawMessage) (any, error) {
		var input T
		if !decodeObject(raw, &input, true) {
			return nil, apperror.Invalid("invalid tool arguments")
		}
		return call(ctx, input)
	}
	return t
}

func NewMCP(services ToolServices, origins []string) *MCP {
	page := map[string]any{"type": "integer", "minimum": 1, "default": 1}
	pageSize := map[string]any{"type": "integer", "minimum": 1, "maximum": pagination.MaxPageSize, "default": pagination.DefaultPageSize}
	tools := []tool{
		makeTool("list_users", "分页查询用户", "/api/v1/users", map[string]map[string]any{
			"page": page, "page_size": pageSize, "status": {"type": "string", "enum": []string{"enabled", "disabled"}},
		}, nil, services.listUsers),
		makeTool("get_system_status", "健康检查与依赖状态", "", nil, nil, func(ctx context.Context, _ struct{}) (any, error) {
			return services.Readiness(ctx), nil
		}),
		makeTool("query_logs", "查询统一审计日志", "/api/v1/logs", map[string]map[string]any{
			"page": page, "page_size": pageSize,
			"type":     {"type": "string", "enum": []string{audit.TypeOperation, audit.TypeLogin, audit.TypeRequest}},
			"username": {"type": "string"}, "result": {"type": "string"},
			"start_at": {"type": "string", "format": "date-time"}, "end_at": {"type": "string", "format": "date-time"},
		}, nil, services.queryLogs),
		makeTool("list_skills", "列出官方操作技能", "/api/v1/skills", nil, nil, func(_ context.Context, _ struct{}) (any, error) {
			items, err := services.Skills.List()
			return skillList{Items: items}, err
		}),
		makeTool("get_skill", "读取技能正文", "/api/v1/skills/:name", map[string]map[string]any{
			"name": {"type": "string", "pattern": skillNamePattern.String()},
		}, []string{"name"}, func(_ context.Context, input SkillName) (any, error) {
			return services.Skills.Get(input.Name)
		}),
		makeTool("get_dict_items", "按类型码查询启用的字典项", "/api/v1/dicts/:code", map[string]map[string]any{
			"type_code": {"type": "string", "minLength": 1, "maxLength": 64},
		}, []string{"type_code"}, services.getDictItems),
	}
	return &MCP{tools: tools, authorize: services.Authorize, origins: origins}
}

type pageInput struct {
	Page     *int `json:"page"`
	PageSize *int `json:"page_size"`
}

func (q pageInput) Validate() error {
	p := q.params()
	if p.Page < 1 || p.PageSize < 1 || p.PageSize > pagination.MaxPageSize || p.Page-1 > math.MaxInt/p.PageSize {
		return apperror.Invalid("invalid page or page_size")
	}
	return nil
}

func (q pageInput) params() pagination.Params {
	p := pagination.Params{Page: 1, PageSize: pagination.DefaultPageSize}
	if q.Page != nil {
		p.Page = *q.Page
	}
	if q.PageSize != nil {
		p.PageSize = *q.PageSize
	}
	return p
}

type usersInput struct {
	pageInput
	Status string `json:"status"`
}

func (q usersInput) Validate() error {
	if q.Status != "" {
		if err := validate.Status(q.Status); err != nil {
			return err
		}
	}
	return q.pageInput.Validate()
}

type userSummary struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Status   string `json:"status"`
}

func (s ToolServices) listUsers(ctx context.Context, input usersInput) (any, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	principal, _ := contextx.PrincipalFrom(ctx)
	scope, err := s.Scope.Resolve(ctx, principal)
	if err != nil {
		return nil, err
	}
	p := input.params()
	page, err := s.Users.List(ctx, user.Actor{UserID: principal.UserID, TenantID: principal.TenantID},
		user.UserFilter{Status: input.Status, Scope: user.ScopeFilterFor(scope)}, p.Page, p.PageSize)
	if err != nil {
		return nil, err
	}
	items := make([]userSummary, 0, len(page.Items))
	for _, row := range page.Items {
		items = append(items, userSummary{ID: row.ID, Username: row.Username, Status: row.Status})
	}
	return response.PageData{Items: items, Total: page.Total, Page: p.Page, PageSize: p.PageSize}, nil
}

type logsInput struct {
	pageInput
	Type     string `json:"type"`
	Username string `json:"username"`
	Result   string `json:"result"`
	StartAt  string `json:"start_at"`
	EndAt    string `json:"end_at"`
}

func (s ToolServices) queryLogs(ctx context.Context, input logsInput) (any, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	p := input.params()
	filter := audit.LogFilter{Type: input.Type, Result: input.Result, Username: input.Username, Page: p.Page, PageSize: p.PageSize}
	if err := filter.ValidateQuery(input.StartAt, input.EndAt); err != nil {
		return nil, err
	}
	principal, _ := contextx.PrincipalFrom(ctx)
	scope, err := s.Scope.Resolve(ctx, principal)
	if err != nil {
		return nil, err
	}
	page, err := s.Audit.List(ctx, audit.Actor{UserID: principal.UserID, TenantID: principal.TenantID, Scope: scope}, filter)
	if err != nil {
		return nil, err
	}
	items := make([]audit.LogView, 0, len(page.Items))
	for _, row := range page.Items {
		items = append(items, audit.ToLogView(row))
	}
	return response.PageData{Items: items, Total: page.Total, Page: p.Page, PageSize: p.PageSize}, nil
}

type dictInput struct {
	TypeCode string `json:"type_code"`
}

func (q dictInput) Validate() error {
	if strings.TrimSpace(q.TypeCode) == "" {
		return apperror.Invalid("type_code is required")
	}
	return validate.MaxLen(q.TypeCode, 64, "type_code")
}

func (s ToolServices) getDictItems(ctx context.Context, input dictInput) (any, error) {
	if err := input.Validate(); err != nil {
		return nil, err
	}
	principal, _ := contextx.PrincipalFrom(ctx)
	rows, err := s.Dictionary.EnabledByCode(ctx, dictionary.Actor{TenantID: principal.TenantID, UserID: principal.UserID}, input.TypeCode, false)
	if err != nil {
		return nil, err
	}
	items := make([]dictionary.ItemView, 0, len(rows))
	for _, row := range rows {
		items = append(items, dictionary.ToItemView(row))
	}
	return items, nil
}

func (m *MCP) callTool(ctx context.Context, input callInput) (any, error) {
	for _, tool := range m.tools {
		if tool.Name != input.Name {
			continue
		}
		if tool.permission != "" {
			if err := m.authorize(ctx, http.MethodGet, tool.permission); err != nil {
				return nil, err
			}
		}
		return tool.call(ctx, input.Arguments)
	}
	return nil, apperror.Invalid("unknown tool")
}
