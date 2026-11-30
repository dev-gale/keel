package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/config"
	"keel/server/internal/modules/system/role"
	"keel/server/internal/modules/system/tenant"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/authz"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/outbox"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
)

const x1Password = "Integration@Test123"

type x1Fixture struct {
	db      *gorm.DB
	redis   *redis.Client
	auth    *auth.Service
	authz   *authz.Service
	router  *gin.Engine
	tenant  model.Tenant
	user    model.User
	offline atomic.Bool
}

func setupX1(t *testing.T, rls bool) *x1Fixture {
	t.Helper()
	dsn, runtime, addr := os.Getenv("TEST_DATABASE_DSN"), os.Getenv("TEST_RUNTIME_DATABASE_DSN"), os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || addr == "" || rls && runtime == "" {
		t.Skip("set TEST_DATABASE_DSN and TEST_REDIS_ADDR, plus TEST_RUNTIME_DATABASE_DSN for RLS")
	}
	if err := database.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	if !rls {
		runtime = ""
	}
	db, manager, err := database.OpenTenantAware(config.DatabaseConfig{DSN: dsn, RuntimeDSN: runtime}, false)
	if err != nil {
		t.Fatal(err)
	}
	control := manager.ControlSQL()
	if control == nil {
		control, err = db.DB()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = manager.Close(); _ = control.Close() })
	rdb := redis.NewClient(&redis.Options{Addr: addr, DB: 13})
	t.Cleanup(func() { _ = rdb.Close() })
	if err := rdb.Ping(t.Context()).Err(); err != nil {
		t.Fatal(err)
	}
	cfg := config.AuthConfig{
		HashSecret: "test-session-revocation-hash-secret", CookieName: "x1_refresh", PasswordMinLength: 12,
		AccessTTL: config.Duration{Duration: time.Minute}, RefreshTTL: config.Duration{Duration: time.Hour},
		SessionAbsoluteTTL: config.Duration{Duration: time.Hour}, MaxSessionsPerUser: 10,
		LoginMaxFailures: 20, LoginWindow: config.Duration{Duration: time.Minute},
		MFA: config.MFAConfig{Enabled: true, Issuer: "X1", EncryptionKey: "test-session-revocation-mfa-secret", RecoveryCodes: 4},
	}
	logger, metrics := slog.Default(), observability.NewMetrics()
	service, err := auth.NewService(db, rdb, cfg, config.Features{TenantEnabled: true}, metrics, logger)
	if err != nil {
		t.Fatal(err)
	}
	f := &x1Fixture{db: db, redis: rdb, auth: service, authz: authz.NewService(db, rdb, logger, metrics), router: gin.New()}
	rdb.AddHook(x1RedisHook{offline: &f.offline})
	code := fmt.Sprintf("x1_app_%d", time.Now().UnixNano())
	f.tenant = model.Tenant{Name: code, Code: code, Status: "enabled"}
	f.tenant.TenantID = 1
	if err := db.Create(&f.tenant).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, table := range []string{"outbox_events", "sys_logs", "auth_factors", "auth_recovery_codes",
			"sys_user_roles", "sys_role_menus", "sys_menu_apis", "sys_roles", "sys_menus", "sys_apis", "sys_users"} {
			_ = db.Exec("DELETE FROM "+table+" WHERE tenant_id = ?", f.tenant.ID).Error
		}
		_ = db.Unscoped().Delete(&f.tenant).Error
	})
	hash, err := auth.HashPassword(x1Password)
	if err != nil {
		t.Fatal(err)
	}
	f.user = model.User{Username: code, Nickname: code, Status: "enabled", PasswordHash: hash}
	f.user.TenantID = f.tenant.ID
	if err := db.Create(&f.user).Error; err != nil {
		t.Fatal(err)
	}

	h := auth.NewHandler(service, cfg, nil, nil)
	authGroup := f.router.Group("/auth", auth.RequireAuth(service))
	authGroup.GET("/me", h.Me)
	authGroup.POST("/logout", h.Logout)
	authGroup.PUT("/password", h.ChangePassword)
	authGroup.POST("/account/mfa/confirm", h.AccountMFAConfirm)
	f.router.POST("/auth/refresh", h.Refresh)
	return f
}

type x1RedisHook struct{ offline *atomic.Bool }

func (h x1RedisHook) DialHook(next redis.DialHook) redis.DialHook { return next }
func (h x1RedisHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if h.offline.Load() {
			return errors.New("injected Redis outage")
		}
		return next(ctx, cmd)
	}
}
func (h x1RedisHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		if h.offline.Load() {
			return errors.New("injected Redis outage")
		}
		return next(ctx, cmds)
	}
}

func (f *x1Fixture) login(t *testing.T, password string) *auth.LoginResult {
	t.Helper()
	result, err := f.auth.LoginWithTenant(t.Context(), f.tenant.Code, f.user.Username, password, "", "", "127.0.0.1", "x1-test", "")
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func (f *x1Fixture) request(t *testing.T, method, path, token, body string, cookie *http.Cookie, status, code int) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	if w.Code != status {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, w.Code, status, w.Body.String())
	}
	if code != 0 {
		var envelope struct{ Code int }
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || envelope.Code != code {
			t.Fatalf("%s %s want error code %d: %s (%v)", method, path, code, w.Body.String(), err)
		}
	}
}

func (f *x1Fixture) deliver(t *testing.T, kind string, handler outbox.Handler) {
	t.Helper()
	var events []outbox.Event
	if err := f.db.Table("outbox_events").Where("tenant_id = ? AND kind = ? AND done_at IS NULL", f.tenant.ID, kind).Find(&events).Error; err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 {
		t.Fatalf("missing outbox event %s", kind)
	}
	for _, e := range events {
		if err := handler(t.Context(), e); err != nil {
			t.Fatal(err)
		}
		if err := outbox.NewRepository(f.db).MarkDone(t.Context(), e.ID); err != nil {
			t.Fatal(err)
		}
	}
}

func TestX1PasswordLogoutAndRedisOutage(t *testing.T) {
	f := setupX1(t, false)
	login := f.login(t, x1Password)
	f.request(t, "GET", "/auth/me", login.AccessToken, "", nil, 200, 0)
	newPassword := "NewPassword@Test123"
	f.request(t, "PUT", "/auth/password", login.AccessToken, fmt.Sprintf(`{"old_password":%q,"new_password":%q}`, x1Password, newPassword), nil, 200, 0)
	f.request(t, "GET", "/auth/me", login.AccessToken, "", nil, 401, apperror.CodeSessionRevoked)
	refresh := &http.Cookie{Name: f.auth.Config().CookieName, Value: login.RefreshToken}
	f.request(t, "POST", "/auth/refresh", "", "", refresh, 401, 0)

	login = f.login(t, newPassword)
	f.request(t, "GET", "/auth/me", login.AccessToken, "", nil, 200, 0)
	f.offline.Store(true)
	err := f.auth.ChangePassword(t.Context(), f.user.ID, newPassword, x1Password)
	f.offline.Store(false)
	if err != nil {
		t.Fatalf("password transaction failed during Redis outage: %v", err)
	}
	p := &model.User{}
	if err := f.db.First(p, f.user.ID).Error; err != nil || p.SecurityVersion != 2 || !auth.VerifyPassword(x1Password, p.PasswordHash) {
		t.Fatalf("password and version did not commit together: %v", err)
	}
	// Force the same DB fallback that follows the bounded Redis TTL.
	versionKey := fmt.Sprintf("sv:user:%d", f.user.ID)
	if ttl, err := f.redis.PTTL(t.Context(), versionKey).Result(); err != nil || ttl <= 0 || ttl > time.Minute {
		t.Fatalf("expected a bounded, warmed version cache: %v %v", ttl, err)
	}
	if err := f.redis.Del(t.Context(), versionKey).Err(); err != nil {
		t.Fatal(err)
	}
	f.request(t, "GET", "/auth/me", login.AccessToken, "", nil, 401, apperror.CodeSessionRevoked)
	f.deliver(t, outbox.SessionPurgeRedis, f.auth.HandleSessionPurge)
	login = f.login(t, x1Password)
	f.request(t, "POST", "/auth/logout", login.AccessToken, "", nil, 200, 0)
	f.request(t, "GET", "/auth/me", login.AccessToken, "", nil, 401, apperror.CodeSessionRevoked)
	f.request(t, "GET", "/auth/me", "expired-token", "", nil, 401, apperror.CodeTokenExpired)
}

func TestX1MFARevocationRollback(t *testing.T) {
	f := setupX1(t, false)
	login := f.login(t, x1Password)
	other := f.login(t, x1Password)
	setup, err := f.auth.SetupMFAForUser(t.Context(), f.user.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	fault := errors.New("injected outbox INSERT failure")
	if err := f.db.Callback().Raw().Before("gorm:raw").Register("test:outbox", func(db *gorm.DB) {
		if strings.Contains(db.Statement.SQL.String(), "INSERT INTO outbox_events") {
			_ = db.AddError(fault)
		}
	}); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"code":%q}`, code)
	f.request(t, "POST", "/auth/account/mfa/confirm", login.AccessToken, body, nil, 500, apperror.CodeMFAConfirmFailed)
	f.request(t, "GET", "/auth/me", other.AccessToken, "", nil, 200, 0)
	security, err := f.auth.SecurityInfo(t.Context(), f.user.ID)
	if err != nil || security.MFAEnabled {
		t.Fatalf("MFA committed despite failure: %+v %v", security, err)
	}
	if err := f.db.Callback().Raw().Remove("test:outbox"); err != nil {
		t.Fatal(err)
	}
	f.request(t, "POST", "/auth/account/mfa/confirm", login.AccessToken, body, nil, 200, 0)
	f.request(t, "GET", "/auth/me", other.AccessToken, "", nil, 401, apperror.CodeSessionRevoked)
}

func TestX1DisableTenantAPI(t *testing.T) {
	f := setupX1(t, true)
	login := f.login(t, x1Password)
	f.request(t, "GET", "/auth/me", login.AccessToken, "", nil, 200, 0)
	protected := f.router.Group("", func(c *gin.Context) {
		p := contextx.Principal{UserID: f.user.ID, TenantID: 1, IsSuper: true}
		c.Request = c.Request.WithContext(contextx.WithPrincipal(c.Request.Context(), p))
	})
	svc := tenant.NewService(tenant.NewGormRepository(f.db), policyReloaderAdapter{f.authz}, tenantRevokerAdapter{f.auth}, passwordAdapter{12}, true)
	tenant.NewHandler(svc, datascope.NewResolver(f.db)).RegisterRoutes(protected)
	f.request(t, "PUT", fmt.Sprintf("/tenants/%d", f.tenant.ID), "", `{"name":"Disabled tenant","status":"disabled"}`, nil, 200, 0)
	f.request(t, "GET", "/auth/me", login.AccessToken, "", nil, 401, apperror.CodeSessionRevoked)
	f.request(t, "POST", "/auth/refresh", "", "", &http.Cookie{Name: f.auth.Config().CookieName, Value: login.RefreshToken}, 401, 0)
	f.deliver(t, outbox.SessionPurgeRedis, f.auth.HandleSessionPurge)
}

type failingRoleUsers struct{ *role.GormRepository }

func (failingRoleUsers) UserIDs(context.Context, int64, int64) ([]int64, error) {
	return nil, errors.New("injected UserIDs failure")
}

func TestX1RoleMenuRevokeAndReload(t *testing.T) {
	f := setupX1(t, true)
	entry := model.Role{Code: "x1_observer", Name: "Observer", Status: "enabled", DataScope: "self"}
	menu := model.Menu{Type: "menu", Code: "x1_menu", Name: "X1", Status: "enabled"}
	api := model.API{Path: "/x1-resource", Method: "GET", Name: "X1", Status: "enabled"}
	entry.TenantID, menu.TenantID, api.TenantID = f.tenant.ID, f.tenant.ID, f.tenant.ID
	for _, item := range []any{&entry, &menu, &api} {
		if err := f.db.Create(item).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, link := range []any{
		&model.UserRole{TenantID: f.tenant.ID, UserID: f.user.ID, RoleID: entry.ID},
		&model.RoleMenu{TenantID: f.tenant.ID, RoleID: entry.ID, MenuID: menu.ID},
		&model.MenuAPI{TenantID: f.tenant.ID, MenuID: menu.ID, APIID: api.ID},
	} {
		if err := f.db.Create(link).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := f.authz.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	f.router.GET(api.Path, auth.RequireAuth(f.auth), f.authz.Middleware(), func(c *gin.Context) { c.Status(200) })
	login := f.login(t, x1Password)
	f.request(t, "GET", api.Path, login.AccessToken, "", nil, 200, 0)
	repo := role.NewGormRepository(f.db)
	sessions, policy := sessionRevokerAdapter{f.auth}, policyReloaderAdapter{f.authz}
	protected := f.router.Group("", func(c *gin.Context) {
		p := contextx.Principal{UserID: f.user.ID, TenantID: f.tenant.ID, IsSuper: true}
		c.Request = c.Request.WithContext(contextx.WithPrincipal(c.Request.Context(), p))
	})
	broken := role.NewService(failingRoleUsers{repo}, repo, sessions, policy, slog.Default())
	fixed := role.NewService(repo, repo, sessions, policy, slog.Default())
	resolver := datascope.NewResolver(f.db)
	protected.PUT("/broken/roles/:id/menus", role.NewHandler(broken, resolver).AssignMenus)
	role.NewHandler(fixed, resolver).RegisterRoutes(protected)
	path := fmt.Sprintf("/roles/%d/menus", entry.ID)
	f.request(t, "PUT", "/broken"+path, "", `{"menu_ids":[]}`, nil, 500, apperror.CodeInternal)
	var count int64
	if err := f.db.Model(&model.RoleMenu{}).Where("role_id = ?", entry.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("role grants escaped rollback: %d %v", count, err)
	}
	f.request(t, "GET", api.Path, login.AccessToken, "", nil, 200, 0)
	f.request(t, "PUT", path, "", `{"menu_ids":[]}`, nil, 200, 0)
	f.request(t, "GET", api.Path, login.AccessToken, "", nil, 401, apperror.CodeSessionRevoked)
	f.deliver(t, outbox.AuthzReload, f.authz.HandleReload)
	f.deliver(t, outbox.SessionPurgeRedis, f.auth.HandleSessionPurge)
	login = f.login(t, x1Password)
	f.request(t, "GET", api.Path, login.AccessToken, "", nil, 403, apperror.CodeForbidden)
}
