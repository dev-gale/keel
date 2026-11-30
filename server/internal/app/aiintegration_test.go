package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	_ "github.com/jackc/pgx/v5/stdlib"
	"keel/server/internal/modules/aiintegration"
	"keel/server/internal/modules/basic/audit"
	"keel/server/internal/modules/basic/dictionary"
	"keel/server/internal/modules/system/user"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/payload"
)

const testSkillsDir = "../../../skills"

func TestAIIntegrationPublicLLMs(t *testing.T) {
	router := gin.New()
	skills := aiintegration.NewSkills(testSkillsDir)
	registerLLMs(router, nil, skills, slog.Default())
	protected := router.Group("/api/v1", payload.New(slog.Default()).Middleware(1<<20), auth.RequireAuth(nil))
	skills.RegisterRoutes(protected)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/llms.txt", nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" || w.Header().Get(payload.Header) != "" {
		t.Fatalf("GET /llms.txt = %d, %v", w.Code, w.Header())
	}
	for _, want := range []string{"GET /api/v1/skills", "GET /api/v1/skills/:name", "[backup-ops]", "[system-health]", "[user-management]"} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("llms.txt missing %q", want)
		}
	}
}

func TestAIIntegrationAuthenticated(t *testing.T) {
	f := setupX1(t, true)
	logger := slog.Default()
	sqlDB, err := sql.Open("pgx", os.Getenv("TEST_DATABASE_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	skills := aiintegration.NewSkills(testSkillsDir)
	transport := payload.New(logger)
	api := f.router.Group("/api/v1")
	api.POST("/auth/payload-key", transport.Handshake)
	api.Use(transport.Middleware(1 << 20))
	skills.RegisterRoutes(api.Group("", auth.RequireAuth(f.auth), f.authz.Middleware()))
	users := user.NewGormRepository(f.db)
	auditService := audit.NewService(logger, audit.NewGormRepository(f.db))
	t.Cleanup(auditService.Close)
	dictService := dictionary.NewService(dictionary.NewGormTypeRepository(f.db), dictionary.NewGormItemRepository(f.db), nil, nil, nil)
	aiintegration.NewMCP(aiintegration.ToolServices{
		Users: user.NewService(users, users, nil, nil, nil, nil, logger), Audit: auditService,
		Dictionary: dictService, Skills: skills, Scope: datascope.NewResolver(f.db),
		Readiness: func(ctx context.Context) any { return readiness(ctx, sqlDB, f.redis) }, Authorize: f.authz.Authorize,
	}, nil).Register(f.router, auth.RequireAuth(f.auth))

	peer := newDownloadPayloadPeer(t, f.router, "ai-integration")
	get := func(path, token string, status int) string {
		t.Helper()
		return string(peer.requestWithoutBody(t, f.router, http.MethodGet, path, token, "ai-integration", status))
	}
	get("/api/v1/skills", "", http.StatusUnauthorized)
	get("/api/v1/skills/user-management", "", http.StatusUnauthorized)
	const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`
	f.request(t, http.MethodPost, "/mcp", "", initialize, nil, http.StatusUnauthorized, 0)

	create := func(row any) {
		t.Helper()
		if err := f.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	base := model.SoftAuditBase{AuditBase: model.AuditBase{TenantID: f.tenant.ID}}
	role := model.Role{SoftAuditBase: base, Code: "ai_reader", Name: "AI reader", Status: "enabled", DataScope: "self"}
	create(&role)
	create(&model.UserRole{TenantID: f.tenant.ID, UserID: f.user.ID, RoleID: role.ID})
	menu := model.Menu{SoftAuditBase: base, Code: "ai_reader", Name: "AI reader", Type: "menu", Status: "enabled"}
	create(&menu)
	create(&model.User{SoftAuditBase: base, Username: "other-ai-user", Status: "enabled", PasswordHash: "unused"})
	dictType := model.DictType{SoftAuditBase: base, Code: "ai_test", Name: "AI test", Status: "enabled"}
	create(&dictType)
	t.Cleanup(func() { _ = f.db.Unscoped().Delete(&dictType).Error })
	dictItem := model.DictItem{SoftAuditBase: base, DictTypeID: dictType.ID, Label: "AI item", Value: "item", Status: "enabled"}
	create(&dictItem)
	t.Cleanup(func() { _ = f.db.Unscoped().Delete(&dictItem).Error })
	if err := f.authz.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	token := f.login(t, x1Password).AccessToken
	get("/api/v1/skills", token, http.StatusForbidden)

	rpc := func(body string, code int) json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		f.router.ServeHTTP(w, req)
		var reply struct {
			Result json.RawMessage
			Error  *struct{ Code int }
		}
		if err := json.Unmarshal(w.Body.Bytes(), &reply); err != nil || w.Code != http.StatusOK || w.Header().Get(payload.Header) != "" {
			t.Fatalf("MCP returned %d %s (%v)", w.Code, w.Body, err)
		}
		if code == 0 && (reply.Error != nil || reply.Result == nil) || code != 0 && (reply.Error == nil || reply.Error.Code != code) {
			t.Fatalf("MCP want RPC code %d: %s", code, w.Body)
		}
		return reply.Result
	}
	call := func(name, args string, errorCode int) string {
		t.Helper()
		result := rpc(fmt.Sprintf(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, name, args), errorCode)
		if errorCode != 0 {
			return ""
		}
		var out struct{ Content []struct{ Type, Text string } }
		if err := json.Unmarshal(result, &out); err != nil || len(out.Content) != 1 || out.Content[0].Type != "text" || !json.Valid([]byte(out.Content[0].Text)) {
			t.Fatalf("bad content for %s: %s (%v)", name, result, err)
		}
		return out.Content[0].Text
	}
	if out := rpc(initialize, 0); !strings.Contains(string(out), `"keel-mcp"`) {
		t.Fatalf("unexpected initialize result: %s", out)
	}
	call("list_skills", `{}`, -32003)
	call("list_users", `{}`, -32003)
	for _, path := range []string{"/api/v1/skills", "/api/v1/skills/:name", "/api/v1/users", "/api/v1/logs", "/api/v1/dicts/:code"} {
		api := model.API{SoftAuditBase: base, Method: http.MethodGet, Path: path, Name: path, Status: "enabled"}
		create(&api)
		if err := f.db.Exec("INSERT INTO sys_menu_apis (tenant_id, menu_id, api_id) VALUES (?, ?, ?)", f.tenant.ID, menu.ID, api.ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	create(&model.RoleMenu{TenantID: f.tenant.ID, RoleID: role.ID, MenuID: menu.ID})
	if err := f.authz.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if out := get("/api/v1/skills", token, http.StatusOK); !strings.Contains(out, `"name":"backup-ops"`) {
		t.Fatalf("unexpected skills list: %s", out)
	}
	if out := get("/api/v1/skills/user-management", token, http.StatusOK); !strings.Contains(out, `"content":"---`) {
		t.Fatalf("unexpected skill detail: %s", out)
	}
	call("get_skill", `{"name":"../private"}`, -32602)
	list := rpc(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, 0)
	if !strings.Contains(string(list), `"get_dict_items"`) {
		t.Fatalf("unexpected tools list: %s", list)
	}
	if out := call("list_users", `{"page":1,"page_size":20}`, 0); !strings.Contains(out, f.user.Username) || !strings.Contains(out, `"total":1`) || strings.Contains(out, "other-ai-user") || strings.Contains(out, "password") {
		t.Fatalf("unexpected user data scope: %s", out)
	}
	if out := call("get_system_status", `{}`, 0); !strings.Contains(out, `"redis":true`) {
		t.Fatalf("unexpected readiness: %s", out)
	}
	call("query_logs", `{"type":"request","start_at":"2026-01-01T00:00:00Z"}`, 0)
	call("list_skills", `{}`, 0)
	call("get_skill", `{"name":"backup-ops"}`, 0)
	if out := call("get_dict_items", `{"type_code":"ai_test"}`, 0); !strings.Contains(out, `"label":"AI item"`) {
		t.Fatalf("unexpected dictionary items: %s", out)
	}
	call("get_dict_items", `{"type_code":"missing"}`, -32004)
}
