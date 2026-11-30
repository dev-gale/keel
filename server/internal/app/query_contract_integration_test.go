package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"keel/server/internal/config"
	"keel/server/internal/modules/basic/audit"
	"keel/server/internal/modules/basic/dictionary"
	"keel/server/internal/modules/basic/job"
	systemapi "keel/server/internal/modules/system/api"
	"keel/server/internal/modules/system/position"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/outbox"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
)

func TestX6QueryContractIntegration(t *testing.T) {
	f := setupX1(t, true)
	tenantID := f.tenant.ID
	base := model.SoftAuditBase{AuditBase: model.AuditBase{TenantID: tenantID, CreatedBy: f.user.ID, UpdatedBy: f.user.ID}}
	insert := func(row any) {
		t.Helper()
		if err := f.db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, table := range []string{"sys_positions", "sys_dict_types", "sys_jobs"} {
			if err := f.db.Exec("DELETE FROM "+table+" WHERE tenant_id = ?", tenantID).Error; err != nil {
				t.Errorf("clean up %s: %v", table, err)
			}
		}
	})

	apis := []model.API{
		{SoftAuditBase: base, Method: "GET", Path: "/api/v1/x6/alpha", Name: "Alpha", Status: "enabled"},
		{SoftAuditBase: base, Method: "POST", Path: "/api/v1/x6/beta", Name: "Beta", Status: "disabled"},
	}
	positions := []model.Position{
		{SoftAuditBase: base, Code: "x6_alpha", Name: "Alpha", Status: "enabled"},
		{SoftAuditBase: base, Code: "x6_beta", Name: "Beta", Status: "disabled"},
	}
	dicts := []model.DictType{
		{SoftAuditBase: base, Code: "x6_alpha", Name: "Alpha Dictionary", Status: "enabled"},
		{SoftAuditBase: base, Code: "x6_beta", Name: "Beta Dictionary", Status: "disabled"},
	}
	jobs := []model.Job{
		{SoftAuditBase: base, Name: "Alpha Task", JobType: "go", TargetKey: "x6", ParamsJSON: "{}", CronExpr: "0 0 31 12 *", TimeoutSeconds: 60, Status: "enabled"},
		{SoftAuditBase: base, Name: "Beta Task", JobType: "go", TargetKey: "x6", ParamsJSON: "{}", CronExpr: "0 0 31 12 *", TimeoutSeconds: 60, Status: "disabled"},
	}
	for _, rows := range []any{&apis, &positions, &dicts, &jobs} {
		insert(rows)
	}

	const start = "2026-01-01T00:00:00Z"
	const end = "2026-01-01T08:00:01+08:00"
	instant := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var operationIDs, loginIDs, requestIDs []int64
	success := true
	for i, timestamp := range []time.Time{instant.Add(-time.Second), instant, instant.Add(time.Second), instant.Add(2 * time.Second)} {
		logBase := model.Base{CreatedAt: timestamp}
		operation := model.SysLog{Type: audit.TypeOperation, Base: logBase, TenantID: tenantID, UserID: f.user.ID, Username: f.user.Username, Module: "x6", Action: "update"}
		login := model.SysLog{Type: audit.TypeLogin, Base: logBase, TenantID: tenantID, Username: f.user.Username, Success: &success, ReasonCode: "password"}
		reqLog := model.SysLog{Type: audit.TypeRequest, Base: logBase, TenantID: tenantID, UserID: f.user.ID, Method: "GET", Status: 200, RequestID: fmt.Sprintf("x6-request-%d", i)}
		if i == 1 {
			operation.Action = "create"
			reqLog.RequestID = "x6-exact"
		}
		if i == 2 {
			login.Username = "x6-other-user"
			reqLog.RequestID = "x6-exact-suffix"
		}
		insert(&operation)
		insert(&login)
		insert(&reqLog)
		operationIDs = append(operationIDs, operation.ID)
		loginIDs = append(loginIDs, login.ID)
		requestIDs = append(requestIDs, reqLog.ID)
	}

	resolver := datascope.NewResolver(f.db)
	super := contextx.Principal{TenantID: tenantID, UserID: f.user.ID, IsSuper: true}
	group := f.router.Group("/api/v1", x5Principal(super))
	apiRepo := systemapi.NewGormRepository(f.db)
	systemapi.NewHandler(systemapi.NewService(apiRepo, apiRepo, policyReloaderAdapter{f.authz}), resolver).RegisterRoutes(group)
	position.NewHandler(position.NewService(position.NewGormRepository(f.db)), resolver).RegisterRoutes(group)
	dictService := dictionary.NewService(dictionary.NewGormTypeRepository(f.db), dictionary.NewGormItemRepository(f.db),
		nil, uow.New(f.db), outbox.NewRepository(f.db))
	dictionary.NewHandler(dictService).RegisterRoutes(group)
	jobRepo := job.NewGormRepository(f.db)
	scheduler := job.NewScheduler(jobRepo, job.NewRedisLocker(f.redis), nil, config.JobsConfig{}, slog.Default())
	t.Cleanup(func() {
		if err := scheduler.Stop(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	scheduler.RegisterBuiltin("x6", func(_ context.Context, _ map[string]any) error { return nil })
	job.NewHandler(job.NewService(jobRepo, scheduler), resolver).RegisterRoutes(group)
	auditService := audit.NewService(slog.Default(), audit.NewGormRepository(f.db))
	t.Cleanup(auditService.Close)
	auditHandler := audit.NewHandler(auditService, resolver)
	auditHandler.RegisterRoutes(group)

	assertPage := func(t *testing.T, path string, params url.Values, want ...int64) {
		t.Helper()
		w := httptest.NewRecorder()
		f.router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path+"?"+params.Encode(), nil))
		var envelope struct {
			Code int
			Data struct {
				Items []struct{ ID int64 }
				Total int
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || w.Code != http.StatusOK || envelope.Code != apperror.CodeOK {
			t.Fatalf("GET %s = %d: %s (%v)", path, w.Code, w.Body.String(), err)
		}
		got := make([]int64, 0, len(envelope.Data.Items))
		for _, item := range envelope.Data.Items {
			got = append(got, item.ID)
		}
		if envelope.Data.Items == nil || envelope.Data.Total != len(want) || !slices.Equal(got, want) {
			t.Fatalf("GET %s?%s items = %v, total = %d, want %v", path, params.Encode(), got, envelope.Data.Total, want)
		}
	}

	for _, tc := range []struct {
		path              string
		enabled, disabled int64
	}{
		{"/apis", apis[0].ID, apis[1].ID},
		{"/positions", positions[0].ID, positions[1].ID},
		{"/dict-types", dicts[0].ID, dicts[1].ID},
		{"/jobs", jobs[0].ID, jobs[1].ID},
	} {
		t.Run("status"+tc.path, func(t *testing.T) {
			path := "/api/v1" + tc.path
			assertPage(t, path, url.Values{"status": {"enabled"}}, tc.enabled)
			assertPage(t, path, url.Values{"status": {"disabled"}}, tc.disabled)
			f.request(t, http.MethodGet, path+"?status=unknown", "", "", nil, http.StatusBadRequest, apperror.CodeInvalidArgument)
		})
	}
	for _, tc := range []struct {
		path, logType, param, match, miss string
		id                                int64
	}{
		{"/dict-types", "", "code", "x6_alpha", "x6_alph", dicts[0].ID},
		{"/dict-types", "", "name", "ALPHA", "missing", dicts[0].ID},
		{"/jobs", "", "name", "BETA", "missing", jobs[1].ID},
		{"/logs", audit.TypeOperation, "action", "create", "creat", operationIDs[1]},
		{"/logs", audit.TypeRequest, "request_id", "x6-exact", "x6-exac", requestIDs[1]},
	} {
		t.Run(tc.path+"/"+tc.param, func(t *testing.T) {
			path := "/api/v1" + tc.path
			assertPage(t, path, url.Values{"type": {tc.logType}, tc.param: {tc.match}}, tc.id)
			assertPage(t, path, url.Values{"type": {tc.logType}, tc.param: {tc.miss}})
		})
	}

	for _, tc := range []struct {
		logType string
		ids     []int64
	}{
		{audit.TypeOperation, operationIDs},
		{audit.TypeLogin, loginIDs},
		{audit.TypeRequest, requestIDs},
	} {
		t.Run("time/"+tc.logType, func(t *testing.T) {
			const path = "/api/v1/logs"
			assertPage(t, path, url.Values{"type": {tc.logType}, "start_at": {start}}, tc.ids[3], tc.ids[2], tc.ids[1])
			assertPage(t, path, url.Values{"type": {tc.logType}, "end_at": {end}}, tc.ids[2], tc.ids[1], tc.ids[0])
			assertPage(t, path, url.Values{"type": {tc.logType}, "start_at": {start}, "end_at": {end}}, tc.ids[2], tc.ids[1])
			assertPage(t, path, url.Values{"type": {tc.logType}, "start_at": {start}, "end_at": {"2026-04-01T00:00:00Z"}}, tc.ids[3], tc.ids[2], tc.ids[1])
			for _, params := range []url.Values{
				{"start_at": {"2026-01-01"}},
				{"end_at": {"invalid"}},
				{"start_at": {end}, "end_at": {start}},
				{"start_at": {start}, "end_at": {"2026-04-01T00:00:01Z"}},
			} {
				params.Set("type", tc.logType)
				f.request(t, http.MethodGet, path+"?"+params.Encode(), "", "", nil, http.StatusBadRequest, apperror.CodeInvalidArgument)
			}
		})
	}

	t.Run("login time with data scope", func(t *testing.T) {
		role := model.Role{SoftAuditBase: base, Code: "x6_self", Name: "X6 Self", Status: "enabled", DataScope: "self"}
		insert(&role)
		insert(&model.UserRole{TenantID: tenantID, UserID: f.user.ID, RoleID: role.ID})
		self := contextx.Principal{TenantID: tenantID, UserID: f.user.ID}
		f.router.GET("/self/logs", x5Principal(self), auditHandler.List)
		assertPage(t, "/self/logs", url.Values{
			"type": {audit.TypeLogin}, "start_at": {start}, "end_at": {end},
		}, loginIDs[1])
		assertPage(t, "/self/logs", url.Values{"start_at": {start}, "end_at": {end}},
			requestIDs[2], operationIDs[2], requestIDs[1], loginIDs[1], operationIDs[1])
		assertPage(t, "/api/v1/logs", url.Values{"mine": {"true"}, "start_at": {start}, "end_at": {end}},
			requestIDs[2], operationIDs[2], requestIDs[1], operationIDs[1])
	})

	t.Run("API update", func(t *testing.T) {
		const payload = `{"method":"GET","path":"/api/v1/x6/alpha","name":"Updated","status":"disabled"}`
		f.request(t, http.MethodPut, "/api/v1/apis/9223372036854775807", "", payload, nil, http.StatusNotFound, apperror.CodeNotFound)
		assertX6OKNoData(t, f.router, fmt.Sprintf("/api/v1/apis/%d", apis[0].ID), payload)
		assertPage(t, "/api/v1/apis", url.Values{"status": {"disabled"}, "method": {"GET"}}, apis[0].ID)
	})

	t.Run("job input", func(t *testing.T) {
		const template = `{"name":"New Task","job_type":"go","target_key":"x6","params_json":%q,"cron_expr":%q}`
		updatePath := fmt.Sprintf("/api/v1/jobs/%d", jobs[1].ID)
		for _, payload := range []string{
			fmt.Sprintf(template, "{a:1}", "0 0 31 12 *"),
			fmt.Sprintf(template, "{}", "0 0 31"),
			fmt.Sprintf(template, "{}", "TZ=UTC"),
		} {
			f.request(t, http.MethodPost, "/api/v1/jobs", "", payload, nil, http.StatusBadRequest, apperror.CodeInvalidArgument)
			f.request(t, http.MethodPut, updatePath, "", payload, nil, http.StatusBadRequest, apperror.CodeInvalidArgument)
		}
		f.request(t, http.MethodPost, "/api/v1/jobs", "", fmt.Sprintf(template, `{"a":1}`, "0 0 31 12 *"), nil, http.StatusCreated, 0)
		assertX6OKNoData(t, f.router, updatePath, `{"name":"Updated Task","job_type":"go","target_key":"x6","params_json":"{}","cron_expr":"@daily"}`)
	})
}

func assertX6OKNoData(t *testing.T, router http.Handler, path, body string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	var envelope struct {
		Code    *int
		Message string
		Data    json.RawMessage
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || w.Code != http.StatusOK ||
		envelope.Code == nil || *envelope.Code != apperror.CodeOK || envelope.Message != "ok" || envelope.Data != nil {
		t.Fatalf("PUT %s = %d, expected OK envelope without data: %s (%v)", path, w.Code, w.Body.String(), err)
	}
}
