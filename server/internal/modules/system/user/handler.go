package user

import (
	"strings"

	"github.com/gin-gonic/gin"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/pagination"
	"keel/server/internal/shared/response"
)

// Handler adapts HTTP requests to the user service.
type Handler struct {
	svc       *Service
	dataScope *datascope.Resolver
}

func NewHandler(svc *Service, dataScope *datascope.Resolver) *Handler {
	return &Handler{svc: svc, dataScope: dataScope}
}

func (h *Handler) actor(c *gin.Context) Actor {
	principal := ginutil.Actor(c)
	return Actor{UserID: principal.UserID, TenantID: ginutil.TenantID(c, 1)}
}

// scope resolves the data scope once per request and converts it into the
// repository filter.
func (h *Handler) scope(c *gin.Context) (ScopeFilter, bool) {
	scope, err := h.dataScope.RequestScope(c)
	if err != nil {
		response.Fail(c, err)
		return ScopeFilter{}, false
	}
	return ScopeFilterFor(scope), true
}

func ScopeFilterFor(scope datascope.Scope) ScopeFilter {
	filter := ScopeFilter{All: scope.All, OrgIDs: scope.OrgIDs}
	if condition, args := scope.UserCondition("sys_users"); condition != "" {
		filter.Condition = condition
		filter.ConditionArg = args
	}
	return filter
}

func (h *Handler) List(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	p := pagination.Parse(c)
	filter := UserFilter{
		Keyword: strings.TrimSpace(c.Query("keyword")), Status: c.Query("status"),
		OrgID: c.Query("org_id"), Scope: scope,
	}
	page, err := h.svc.List(c.Request.Context(), h.actor(c), filter, p.Page, p.PageSize)
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := h.views(c, page.Items)
	response.OK(c, response.PageData{Items: views, Total: page.Total, Page: p.Page, PageSize: p.PageSize})
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	row, err := h.svc.Get(c.Request.Context(), h.actor(c), id, scope)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toView(row))
}

func (h *Handler) Create(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	var input CreateInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	id, err := h.svc.Create(c.Request.Context(), h.actor(c), input, scope)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, IDView{ID: id})
}

func (h *Handler) Update(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input UpdateInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.Update(c.Request.Context(), h.actor(c), id, input, scope); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) Delete(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), h.actor(c), id, scope); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) AssignRoles(c *gin.Context) {
	scope, ok := h.dataScope.RequireAllDataScope(c)
	if !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input RoleIDsInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.AssignRoles(c.Request.Context(), h.actor(c), id, input, ScopeFilterFor(scope)); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) SetStatus(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input StatusInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.SetStatus(c.Request.Context(), h.actor(c), id, input, scope); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) ResetPassword(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input PasswordInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), h.actor(c), id, input, scope); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) RevokeSessions(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	if err := h.svc.RevokeSessions(c.Request.Context(), h.actor(c), id, scope); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) ResetMFA(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	if err := h.svc.ResetMFA(c.Request.Context(), h.actor(c), id, scope); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

// views decorates a page of users through the service so listing keeps the
// role/position/org columns of the legacy response.
func (h *Handler) views(c *gin.Context, entries []User) []View {
	rows := h.svc.Decorate(c.Request.Context(), entries)
	views := make([]View, 0, len(rows))
	for _, row := range rows {
		views = append(views, toView(row))
	}
	return views
}

func toView(row UserRow) View {
	return View{
		ID: row.ID, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, OrgID: row.OrgID,
		Username: row.Username, Nickname: row.Nickname, Email: row.Email, Phone: row.Phone,
		Avatar: row.Avatar, Status: row.Status, PasswordChangedAt: row.PasswordChangedAt,
		OrgName: row.OrgName, RoleIDs: row.RoleIDs, RoleNames: row.RoleNames,
		PositionIDs: row.PositionIDs, PositionNames: row.PositionNames,
	}
}
