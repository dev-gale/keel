package app

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/lib/pq"
	"github.com/redis/go-redis/v9"

	"keel/server/internal/config"
	"keel/server/internal/modules/basic/audit"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/authz"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/middleware"
	"keel/server/internal/shared/contextx"
	"keel/server/migrations"
)

func TestUnifiedLogWritersIntegration(t *testing.T) {
	f := setupX1(t, true)
	logger := slog.Default()
	svc := audit.NewService(logger, audit.NewGormRepository(f.db))
	t.Cleanup(svc.Close)
	router := gin.New()
	router.Use(middleware.RequestID(), svc.Middleware(), middleware.Recovery(logger))
	principal := contextx.Principal{TenantID: f.tenant.ID, UserID: f.user.ID, Username: f.user.Username, IsSuper: true}
	api := router.Group("/api/v1")
	audit.NewHandler(svc, datascope.NewResolver(f.db)).RegisterRoutes(api.Group("", x5Principal(principal)))
	api.POST("/things/:id", x5Principal(principal), func(c *gin.Context) { c.Status(http.StatusForbidden) })
	api.POST("/things/:id/panic", x5Principal(principal), func(c *gin.Context) { panic("test recovery") })
	api.POST("/auth/login", func(c *gin.Context) {
		_, err := f.auth.LoginWithTenant(c.Request.Context(), f.tenant.Code, f.user.Username, x1Password, "", "", "127.0.0.1", "audit-test", "")
		if err != nil {
			t.Error(err)
			c.Status(http.StatusUnauthorized)
			return
		}
		c.Status(http.StatusOK)
	})

	prefix := f.tenant.Code + "-audit-"
	t.Cleanup(func() {
		svc.Close()
		if err := f.db.Where("request_id LIKE ?", prefix+"%").Delete(&model.SysLog{}).Error; err != nil {
			t.Error(err)
		}
	})
	for _, tc := range []struct {
		path, id string
		status   int
	}{
		{"/things/123", "denied", http.StatusForbidden},
		{"/things/123/panic", "panic", http.StatusInternalServerError},
		{"/auth/login", "login", http.StatusOK},
		{"/missing", "missing", http.StatusNotFound},
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1"+tc.path, nil)
		req.Header.Set("X-Request-ID", prefix+tc.id)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != tc.status {
			t.Fatalf("%s returned %d, want %d: %s", tc.path, w.Code, tc.status, w.Body)
		}
	}
	svc.Close()

	for _, tc := range []struct {
		id, query        string
		logType, result  string
		tenantID, userID int64
		statusCode       int
	}{
		{"denied", "type=operation&result=denied&mine=true", audit.TypeOperation, audit.ResultDenied, f.tenant.ID, f.user.ID, 403},
		{"panic", "type=request&result=failed&mine=true", audit.TypeRequest, audit.ResultFailed, f.tenant.ID, f.user.ID, 500},
		{"login", "type=login&success=true&mine=true", audit.TypeLogin, audit.ResultSucceeded, f.tenant.ID, f.user.ID, 0},
		{"login", "type=request&method=POST&result=succeeded", audit.TypeRequest, audit.ResultSucceeded, 0, 0, 200},
		{"missing", "type=request&route_path=unmatched", audit.TypeRequest, audit.ResultFailed, 0, 0, 404},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/logs?request_id="+prefix+tc.id+"&"+tc.query, nil))
		var envelope struct {
			Data struct {
				Items []audit.LogView
				Total int
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || w.Code != http.StatusOK ||
			envelope.Data.Total != 1 || len(envelope.Data.Items) != 1 {
			t.Fatalf("%s: %d %s (%v)", tc.query, w.Code, w.Body, err)
		}
		item := envelope.Data.Items[0]
		if item.Type != tc.logType || item.Result != tc.result || item.StatusCode != tc.statusCode ||
			item.TenantID != tc.tenantID || item.UserID != tc.userID ||
			(tc.logType == audit.TypeLogin) != (item.Success != nil) {
			t.Errorf("%s: %+v", tc.query, item)
		}
		var row model.SysLog
		if err := f.db.First(&row, item.ID).Error; err != nil || row.TenantID != tc.tenantID {
			t.Errorf("persisted tenant_id = %d, want %d (%v)", row.TenantID, tc.tenantID, err)
		}
	}
	var count int64
	if err := f.db.Model(&model.SysLog{}).Where("type = ? AND request_id IN ?", audit.TypeOperation,
		[]string{prefix + "login", prefix + "missing"}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("unexpected operation logs: %d (%v)", count, err)
	}
}

func TestUnifiedLogMigrationIntegration(t *testing.T) {
	ctx := t.Context()
	dsn, runtime, redisAddr := os.Getenv("TEST_DATABASE_DSN"), os.Getenv("TEST_RUNTIME_DATABASE_DSN"), os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || runtime == "" || redisAddr == "" {
		t.Skip("set TEST_DATABASE_DSN, TEST_RUNTIME_DATABASE_DSN and TEST_REDIS_ADDR")
	}
	admin, err := database.Open(config.DatabaseConfig{DSN: dsn}, true)
	if err != nil {
		t.Fatal(err)
	}
	adminSQL, err := admin.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = adminSQL.Close() })
	schema := fmt.Sprintf("unified_logs_%d", time.Now().UnixNano())
	if err := admin.Exec("CREATE SCHEMA " + schema).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := admin.Exec("DROP SCHEMA " + schema + " CASCADE").Error; err != nil {
			t.Error(err)
		}
	})

	scoped := func(raw string) *url.URL {
		t.Helper()
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		q := u.Query()
		q.Set("search_path", schema)
		u.RawQuery = q.Encode()
		return u
	}
	dsn = scoped(dsn).String()
	runtimeURL := scoped(runtime)
	db, manager, err := database.OpenTenantAware(config.DatabaseConfig{DSN: dsn, RuntimeDSN: runtimeURL.String()}, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = manager.Close()
		_ = manager.ControlSQL().Close()
	})
	exec := func(query string, args ...any) {
		t.Helper()
		if err := db.Exec(query, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	create := func(row any) {
		t.Helper()
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	source, err := iofs.New(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	migrator, err := migrate.NewWithSourceInstance("iofs", source, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = migrator.Close() })
	if err := migrator.Migrate(13); err != nil {
		t.Fatal(err)
	}

	base := model.SoftAuditBase{AuditBase: model.AuditBase{TenantID: 1}}
	role := model.Role{SoftAuditBase: base, Code: "logs_test", Name: "Logs", Status: "enabled", DataScope: "all"}
	user := model.User{SoftAuditBase: base, Username: "logs_test", PasswordHash: "unused", Status: "enabled"}
	create(&role)
	create(&user)
	create(&model.UserRole{TenantID: 1, RoleID: role.ID, UserID: user.ID})
	var operationAPI, operationMenu int64
	for _, logType := range []string{audit.TypeOperation, audit.TypeLogin, audit.TypeRequest} {
		api := model.API{SoftAuditBase: base, Method: "GET", Path: "/api/v1/" + logType + "-logs", Name: logType, Status: "enabled"}
		menu := model.Menu{SoftAuditBase: base, Type: "menu", Code: "system_" + logType + "_log", Name: logType, Status: "enabled"}
		create(&api)
		create(&menu)
		exec("INSERT INTO sys_menu_apis (tenant_id, menu_id, api_id) VALUES (1, ?, ?)", menu.ID, api.ID)
		if logType == audit.TypeOperation {
			operationAPI, operationMenu = api.ID, menu.ID
		} else {
			create(&model.RoleMenu{TenantID: 1, RoleID: role.ID, MenuID: menu.ID})
		}
	}
	exec("INSERT INTO sys_operation_logs (tenant_id, user_id, username, module, action, detail_json, request_id) VALUES (1, ?, ?, 'users', 'change', '{\"changed\":true}', 'legacy-op')", user.ID, user.Username)
	exec("INSERT INTO sys_login_logs (tenant_id, username, success) VALUES (1, ?, false)", user.Username)
	exec("INSERT INTO sys_request_logs (tenant_id, request_id, method, route_path, status, latency_ms) VALUES (1, 'legacy-ok', 'GET', '/ok', 204, 1), (1, 'legacy-denied', 'GET', '/denied', 401, 2), (1, 'legacy-failed', 'GET', '/failed', 500, 3)")
	if err := migrator.Migrate(14); err != nil {
		t.Fatal(err)
	}
	roleName := pq.QuoteIdentifier(runtimeURL.User.Username())
	exec("GRANT USAGE ON SCHEMA " + schema + " TO " + roleName)
	exec("GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA " + schema + " TO " + roleName)
	exec("GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA " + schema + " TO " + roleName)
	exec("INSERT INTO sys_logs (type, tenant_id, request_id) VALUES ('request', 0, 'sentinel'), ('request', 99, 'other-tenant')")

	var rows []model.SysLog
	if err := db.Order("id").Find(&rows).Error; err != nil || len(rows) != 7 {
		t.Fatalf("migrated logs = %d (%v)", len(rows), err)
	}
	if rows[0].Type != audit.TypeOperation || rows[0].UserID != user.ID || rows[0].Result != "" || rows[0].StatusCode != 0 ||
		rows[1].Type != audit.TypeLogin || rows[1].Success == nil || *rows[1].Success || rows[1].Result != audit.ResultFailed ||
		rows[1].ReasonCode != "unknown" || rows[2].Result != audit.ResultSucceeded || rows[3].Result != audit.ResultDenied ||
		rows[4].Result != audit.ResultFailed || rows[4].StatusCode != 500 {
		t.Fatalf("unexpected migrated rows: %+v", rows[:5])
	}
	for _, table := range []string{"sys_operation_logs", "sys_login_logs", "sys_request_logs"} {
		if db.Migrator().HasTable(table) {
			t.Fatalf("legacy table %s still exists", table)
		}
	}
	var api model.API
	var menu model.Menu
	if err := db.First(&api, operationAPI).Error; err != nil || api.Path != "/api/v1/logs" || api.Name != "日志查询" {
		t.Fatalf("morphed API = %+v (%v)", api, err)
	}
	if err := db.First(&menu, operationMenu).Error; err != nil || menu.Code != "system_log" || menu.Component != "System/Log" {
		t.Fatalf("morphed menu = %+v (%v)", menu, err)
	}

	rdb := redis.NewClient(&redis.Options{Addr: redisAddr, DB: 13})
	t.Cleanup(func() { _ = rdb.Close() })
	authz := authz.NewService(db, rdb, slog.Default(), nil)
	if err := authz.Reload(ctx, false); err != nil {
		t.Fatal(err)
	}
	repo := audit.NewGormRepository(db)
	svc := audit.NewService(slog.Default(), repo)
	t.Cleanup(svc.Close)
	router := gin.New()
	principal := contextx.Principal{UserID: user.ID, TenantID: 1}
	apiGroup := router.Group("/api/v1", x5Principal(principal), authz.Middleware())
	audit.NewHandler(svc, datascope.NewResolver(db)).RegisterRoutes(apiGroup)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/logs", nil))
	var payload struct {
		Data struct {
			Total int
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil || w.Code != http.StatusOK || payload.Data.Total != 6 {
		t.Fatalf("migrated authorization or scope: %d %s (%v)", w.Code, w.Body, err)
	}
	runtimeDB, err := manager.ForTenant(1)
	if err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := runtimeDB.Model(&model.SysLog{}).Count(&count).Error; err != nil || count != 6 {
		t.Fatalf("runtime RLS count = %d, want 6 (%v)", count, err)
	}
	for _, path := range []string{"/operation-logs", "/login-logs", "/request-logs"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1"+path, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s returned %d, want 404", path, w.Code)
		}
	}
	if err := migrator.Steps(-1); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int64{"sys_operation_logs": 1, "sys_login_logs": 1, "sys_request_logs": 5} {
		if err := db.Table(table).Count(&count).Error; err != nil || count != want {
			t.Errorf("rollback %s count = %d, want %d (%v)", table, count, want, err)
		}
	}
	if err := db.First(&api, operationAPI).Error; err != nil || api.Path != "/api/v1/operation-logs" {
		t.Errorf("rollback API = %+v (%v)", api, err)
	}
	if db.Migrator().HasTable("sys_logs") {
		t.Error("unified table still exists after rollback")
	}
}
