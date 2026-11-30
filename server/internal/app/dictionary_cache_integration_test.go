package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/modules/basic/dictionary"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/outbox"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
)

func TestP2DictionaryCacheIntegration(t *testing.T) {
	f := setupX1(t, true)
	tenantID := f.tenant.ID
	principal := contextx.Principal{TenantID: tenantID, UserID: f.user.ID}
	ctx := contextx.WithPrincipal(t.Context(), principal)
	actor := dictionary.Actor{TenantID: tenantID, UserID: f.user.ID}
	t.Cleanup(func() {
		for _, table := range []string{"sys_dict_items", "sys_dict_types"} {
			if err := f.db.Exec("DELETE FROM "+table+" WHERE tenant_id = ?", tenantID).Error; err != nil {
				t.Error(err)
			}
		}
	})
	types := []model.DictType{
		{Code: "source", Name: "Source", Status: "enabled"},
		{Code: "destination", Name: "Destination", Status: "enabled"},
	}
	for i := range types {
		types[i].TenantID = tenantID
	}
	if err := f.db.Create(&types).Error; err != nil {
		t.Fatal(err)
	}
	repo := outbox.NewRepository(f.db)
	work := uow.New(f.db)
	metrics := observability.NewMetrics()
	cache := dictionary.NewRedisCache(f.redis, metrics)
	service := dictionary.NewService(dictionary.NewGormTypeRepository(f.db), dictionary.NewGormItemRepository(f.db), cache, work, repo)
	dictionary.NewHandler(service).RegisterRoutes(f.router.Group("/api/v1", x5Principal(principal)))
	request := func(method, path, body string, status int) json.RawMessage {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		f.router.ServeHTTP(w, req)
		var envelope struct{ Data json.RawMessage }
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || w.Code != status {
			t.Fatalf("%s %s: %d %s (%v)", method, path, w.Code, w.Body.String(), err)
		}
		return envelope.Data
	}
	assertValues := func(path string, want ...string) {
		t.Helper()
		var items []dictionary.ItemView
		if err := json.Unmarshal(request("GET", "/dicts/"+path, "", 200), &items); err != nil || items == nil {
			t.Fatalf("%s returned invalid items: %+v (%v)", path, items, err)
		}
		var values []string
		for _, item := range items {
			values = append(values, item.Value)
		}
		if !slices.Equal(values, want) {
			t.Fatalf("%s returned %v, want %v", path, values, want)
		}
	}
	payload := func(typeID int64, value string) string {
		return fmt.Sprintf(`{"dict_type_id":%d,"value":%q,"label":%q}`, typeID, value, value)
	}
	assertValues("source")
	var created dictionary.IDView
	if err := json.Unmarshal(request("POST", "/dict-items", payload(types[0].ID, "one"), 201), &created); err != nil || created.ID == 0 {
		t.Fatalf("create item: %+v (%v)", created, err)
	}
	itemPath := fmt.Sprintf("/dict-items/%d", created.ID)
	assertValues("source", "one")
	request("PUT", itemPath, payload(types[0].ID, "two"), 200)
	assertValues("source", "two")
	assertValues("destination")
	request("PUT", itemPath, payload(types[1].ID, "three"), 200)
	assertValues("source")
	assertValues("destination", "three")
	request("DELETE", itemPath, "", 200)
	assertValues("destination")
	request("GET", "/dicts/source?bypass_cache=yes", "", 400)

	worker := outbox.NewWorker(repo, map[string]outbox.Handler{outbox.DictInvalidate: service.HandleInvalidate}, outbox.WorkerOptions{})
	if err := worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var count int64
	outboxQuery := func() *gorm.DB {
		return f.db.Table("outbox_events").Where("tenant_id = ? AND kind = ?", tenantID, outbox.DictInvalidate)
	}
	if err := outboxQuery().Where("done_at IS NOT NULL").Count(&count).Error; err != nil || count != 4 {
		t.Fatalf("expected four completed events, got %d (%v)", count, err)
	}
	assertValues("source")
	key := fmt.Sprintf("dict:version:%d", tenantID)
	previous, err := f.redis.Get(ctx, key).Result()
	if err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("force rollback")
	if err := work.Do(ctx, func(ctx context.Context) error {
		_, err := service.CreateItem(ctx, actor, dictionary.ItemInput{DictTypeID: types[0].ID, Label: "rollback", Value: "rollback"})
		if err != nil {
			return err
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatalf("expected rollback: %v", err)
	}
	assertValues("source?bypass_cache=true")
	if current, err := f.redis.Get(ctx, key).Result(); err != nil || current != previous {
		t.Fatalf("rollback changed the cache version: %q (%v)", current, err)
	}
	if err := outboxQuery().Count(&count).Error; err != nil || count != 4 {
		t.Fatalf("rollback persisted an outbox event: %d (%v)", count, err)
	}

	hook := &p2DictRedisHook{key: key, blocked: true}
	f.redis.AddHook(hook)
	request("POST", "/dict-items", payload(types[0].ID, "after-retry"), 201)
	assertValues("source")
	assertValues("source?bypass_cache=true", "after-retry")
	if err := worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var pending outbox.Event
	if err := outboxQuery().Where("done_at IS NULL").Take(&pending).Error; err != nil {
		t.Fatal(err)
	}
	if pending.Attempts != 1 || !strings.Contains(pending.LastError, "injected dictionary invalidation failure") {
		t.Fatalf("expected pending retry, got %+v", pending)
	}
	w := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/metrics", nil))
	if !strings.Contains(w.Body.String(), "\ndict_cache_invalidation_failed_total 2\n") {
		t.Fatalf("expected one fast-path failure and one outbox failure in metrics")
	}
	hook.blocked = false
	if err := f.db.Exec("UPDATE outbox_events SET next_run_at = now() WHERE id = ?", pending.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	var finished outbox.Event
	if err := outboxQuery().Where("id = ?", pending.ID).Take(&finished).Error; err != nil ||
		finished.Attempts != 2 || finished.DoneAt == nil || finished.LastError != "" {
		t.Fatalf("expected successful retry, got %+v (%v)", finished, err)
	}
	assertValues("source", "after-retry")
	request("PUT", fmt.Sprintf("/dict-types/%d", types[0].ID), `{"code":"renamed","name":"Renamed"}`, 200)
	f.request(t, "GET", "/api/v1/dicts/source", "", "", nil, 404, apperror.CodeNotFound)
	assertValues("renamed", "after-retry")
}

type p2DictRedisHook struct {
	key     string
	blocked bool
}

func (*p2DictRedisHook) DialHook(next redis.DialHook) redis.DialHook { return next }

func (*p2DictRedisHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func (h *p2DictRedisHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if h.blocked && cmd.Name() == "set" && cmd.Args()[1] == h.key {
			return errors.New("injected dictionary invalidation failure")
		}
		return next(ctx, cmd)
	}
}
