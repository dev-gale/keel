package app

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"keel/server/internal/modules/basic/audit"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/middleware"
	"keel/server/internal/shared/contextx"
)

func TestUnifiedLogWritersIntegration(t *testing.T) {
	f := setupX1(t)
	logger := slog.Default()
	svc := audit.NewService(logger, audit.NewGormRepository(f.db))
	t.Cleanup(svc.Close)
	router := gin.New()
	router.Use(middleware.RequestID(), svc.Middleware(), middleware.Recovery(logger))
	principal := contextx.Principal{UserID: f.user.ID, Username: f.user.Username, IsSuper: true}
	api := router.Group("/api/v1")
	audit.NewHandler(svc, datascope.NewResolver(f.db)).RegisterRoutes(api.Group("", x5Principal(principal)))
	api.POST("/things/:id", x5Principal(principal), func(c *gin.Context) { c.Status(http.StatusForbidden) })
	api.POST("/things/:id/panic", x5Principal(principal), func(c *gin.Context) { panic("test recovery") })
	api.POST("/auth/login", func(c *gin.Context) {
		_, err := f.auth.Login(c.Request.Context(), f.user.Username, x1Password, "", "", "127.0.0.1", "audit-test", "")
		if err != nil {
			t.Error(err)
			c.Status(http.StatusUnauthorized)
			return
		}
		c.Status(http.StatusOK)
	})

	prefix := f.user.Username + "-audit-"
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
		id, query       string
		logType, result string
		userID          int64
		statusCode      int
	}{
		{"denied", "type=operation&result=denied&mine=true", audit.TypeOperation, audit.ResultDenied, f.user.ID, 403},
		{"panic", "type=request&result=failed&mine=true", audit.TypeRequest, audit.ResultFailed, f.user.ID, 500},
		{"login", "type=login&success=true&mine=true", audit.TypeLogin, audit.ResultSucceeded, f.user.ID, 0},
		{"login", "type=request&method=POST&result=succeeded", audit.TypeRequest, audit.ResultSucceeded, 0, 200},
		{"missing", "type=request&route_path=unmatched", audit.TypeRequest, audit.ResultFailed, 0, 404},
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
			item.UserID != tc.userID ||
			(tc.logType == audit.TypeLogin) != (item.Success != nil) {
			t.Errorf("%s: %+v", tc.query, item)
		}
		var row model.SysLog
		if err := f.db.First(&row, item.ID).Error; err != nil || row.UserID != tc.userID {
			t.Errorf("persisted user_id = %d, want %d (%v)", row.UserID, tc.userID, err)
		}
	}
	var count int64
	if err := f.db.Model(&model.SysLog{}).Where("type = ? AND request_id IN ?", audit.TypeOperation,
		[]string{prefix + "login", prefix + "missing"}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("unexpected operation logs: %d (%v)", count, err)
	}
}
