package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/modules/system/menu"
	"keel/server/internal/modules/system/role"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/authz"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/outbox"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
)

func TestRoleAuthorizationOutboxAndStatus(t *testing.T) {
	f := setupX1(t, true)
	tenantID := f.tenant.ID
	audit := model.AuditBase{TenantID: tenantID}
	base := model.SoftAuditBase{AuditBase: audit}
	org := model.Org{SoftAuditBase: base, Code: "x5", Name: "X5", Status: "enabled"}
	root := model.Menu{SoftAuditBase: base, Code: "x5_root", Name: "Root", Type: "directory", Status: "enabled"}
	api := model.API{SoftAuditBase: base, Method: "GET", Path: "/x5/local", Name: "X5", GroupName: "X5", Status: "enabled"}
	for _, row := range []any{&org, &root, &api} {
		if err := f.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		f.db.Where("tenant_id = ?", tenantID).Delete(&model.RoleOrg{})
		f.db.Unscoped().Delete(&org)
	})
	children := []model.Menu{
		{SoftAuditBase: base, ParentID: &root.ID, Code: "x5_selected", Name: "Selected", Type: "menu", Status: "enabled"},
		{SoftAuditBase: base, ParentID: &root.ID, Code: "x5_other", Name: "Other", Type: "menu", Status: "enabled"},
		{SoftAuditBase: base, ParentID: &root.ID, Code: "x5_third", Name: "Third", Type: "menu", Status: "enabled"},
	}
	if err := f.db.Create(&children).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&model.MenuAPI{TenantID: tenantID, MenuID: children[0].ID, APIID: api.ID}).Error; err != nil {
		t.Fatal(err)
	}
	principal := contextx.Principal{UserID: f.user.ID, TenantID: tenantID}
	actor := principal
	actor.IsSuper = true
	admin := f.router.Group("", x5Principal(actor))
	repo := role.NewGormRepository(f.db)
	policy := policyReloaderAdapter{f.authz}
	scope := datascope.NewResolver(f.db)
	svc := role.NewService(repo, repo, sessionRevokerAdapter{f.auth}, policy, slog.Default())
	role.NewHandler(svc, scope).RegisterRoutes(admin)
	menuRepo := menu.NewGormRepository(f.db)
	menu.NewHandler(menu.NewService(menuRepo, menuRepo, policy), scope).RegisterRoutes(admin)

	f.request(t, "POST", "/roles", "", fmt.Sprintf(`{"code":"x5_role","name":"X5","data_scope":"custom_org","menu_ids":[%d],"org_ids":[%d]}`, children[0].ID, org.ID), nil, 201, 0)
	var entry model.Role
	if err := f.db.Where("tenant_id = ? AND code = ?", tenantID, "x5_role").First(&entry).Error; err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/roles/%d", entry.ID)
	assertGrants := func(status string) {
		t.Helper()
		w := httptest.NewRecorder()
		f.router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		var envelope struct{ Data role.View }
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || w.Code != 200 {
			t.Fatalf("GET %s = %d: %s (%v)", path, w.Code, w.Body.String(), err)
		}
		detail := envelope.Data
		if detail.Status != status || detail.DataScope != "custom_org" ||
			!slices.Equal(detail.OrgIDs, []int64{org.ID}) ||
			!slices.Equal(detail.MenuIDs, []int64{root.ID, children[0].ID}) {
			t.Fatalf("unexpected role detail: %+v", detail)
		}
	}
	assertGrants("enabled")
	f.request(t, "PUT", path+"/menus", "", `{"menu_ids":[9223372036854775807]}`, nil, 400, apperror.CodeInvalidArgument)
	f.request(t, "PUT", path+"/menus", "", fmt.Sprintf(`{"menu_ids":[%d]}`, children[0].ID), nil, 200, 0)
	assertGrants("enabled")
	if err := f.db.Create(&model.UserRole{TenantID: tenantID, RoleID: entry.ID, UserID: f.user.ID}).Error; err != nil {
		t.Fatal(err)
	}
	// Drain the create and assignment events before injecting the outage.
	f.deliver(t, outbox.AuthzReload, f.authz.HandleReload)

	// The peer uses request-time catch-up only. It never starts the subscriber.
	peer := authz.NewService(f.db, f.redis, slog.Default(), nil)
	allowed := func(c *gin.Context) { c.Status(http.StatusOK) }
	f.router.GET(api.Path, x5Principal(principal), f.authz.Middleware(), allowed)
	f.router.GET("/x5/peer", x5Principal(principal), peer.Middleware(), allowed)
	peerAPI := model.API{SoftAuditBase: base, Method: "GET", Path: "/x5/peer", Name: "Peer", GroupName: "X5", Status: "enabled"}
	if err := f.db.Create(&peerAPI).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&model.MenuAPI{TenantID: tenantID, MenuID: children[0].ID, APIID: peerAPI.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.authz.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if err := peer.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	f.request(t, "GET", api.Path, "", "", nil, 200, 0)
	f.request(t, "GET", peerAPI.Path, "", "", nil, 200, 0)

	hook := &x5IncrHook{}
	hook.block.Store(true)
	f.redis.AddHook(hook)
	f.request(t, "PUT", path, "", fmt.Sprintf(`{"code":"x5_role","name":"X5","data_scope":"custom_org","status":"disabled","org_ids":[%d]}`, org.ID), nil, 200, 0)
	if hook.calls.Load() != 0 {
		t.Fatal("role request tried to publish the policy version")
	}
	assertGrants("disabled")
	f.request(t, "GET", api.Path, "", "", nil, 403, apperror.CodeForbidden)
	f.request(t, "GET", peerAPI.Path, "", "", nil, 200, 0)

	worker := outbox.NewWorker(outbox.NewRepository(f.db), map[string]outbox.Handler{
		outbox.AuthzReload: f.authz.HandleReload, outbox.SessionPurgeRedis: f.auth.HandleSessionPurge,
	}, outbox.WorkerOptions{})
	workerCtx := contextx.WithPrincipal(t.Context(), actor) // Claim only this tenant's events via RLS.
	if err := worker.RunOnce(workerCtx); err != nil {
		t.Fatal(err)
	}
	var event outbox.Event
	eventQuery := func() *gorm.DB {
		return f.db.Table("outbox_events").Where("tenant_id = ? AND kind = ?", tenantID, outbox.AuthzReload).Order("id DESC")
	}
	if err := eventQuery().Take(&event).Error; err != nil {
		t.Fatal(err)
	}
	if event.Attempts != 1 || event.DoneAt != nil || event.LastError != "bump authz version: injected authz INCR failure" || hook.calls.Load() != 1 {
		t.Fatalf("expected a pending retry after INCR failure: %+v", event)
	}
	hook.block.Store(false)
	if err := f.db.Exec("UPDATE outbox_events SET next_run_at = now() WHERE id = ?", event.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := worker.RunOnce(workerCtx); err != nil {
		t.Fatal(err)
	}
	event = outbox.Event{}
	if err := eventQuery().Take(&event).Error; err != nil || event.Attempts != 2 || event.DoneAt == nil {
		t.Fatalf("retry did not finish: %+v, %v", event, err)
	}
	f.request(t, "GET", peerAPI.Path, "", "", nil, 403, apperror.CodeForbidden)

	f.request(t, "PUT", path+"/status", "", `{"status":"invalid"}`, nil, 400, apperror.CodeInvalidArgument)
	f.request(t, "PUT", path+"/status", "", `{"status":"enabled"}`, nil, 200, 0)
	assertGrants("enabled")
	f.request(t, "GET", api.Path, "", "", nil, 200, 0)

	hook.block.Store(true)
	menuPath := fmt.Sprintf("/menus/%d", children[0].ID)
	f.request(t, "PUT", menuPath, "", fmt.Sprintf(`{"parent_id":%d,"code":"x5_selected","name":"Selected","type":"menu","path":"/selected","component":"Selected","status":"disabled","api_ids":[%d]}`, root.ID, api.ID), nil, 200, 0)
	f.request(t, "GET", api.Path, "", "", nil, 403, apperror.CodeForbidden)

	f.request(t, "PUT", path+"/status", "", `{"status":"disabled"}`, nil, 200, 0)
	assertGrants("disabled")
}

func x5Principal(principal contextx.Principal) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(contextx.WithPrincipal(c.Request.Context(), principal))
	}
}

type x5IncrHook struct {
	block atomic.Bool
	calls atomic.Int64
}

func (*x5IncrHook) DialHook(next redis.DialHook) redis.DialHook { return next }
func (*x5IncrHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (h *x5IncrHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() == "incr" && len(cmd.Args()) == 2 && cmd.Args()[1] == "authz:version" {
			h.calls.Add(1)
			if h.block.Load() {
				return errors.New("injected authz INCR failure")
			}
		}
		return next(ctx, cmd)
	}
}
