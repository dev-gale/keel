package observability_test

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"keel/server/internal/platform/middleware"
	"keel/server/internal/platform/observability"
)

func TestHandlerMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		method, path, route, outcome string
		canceled                     bool
	}{
		{"GET", "/items/42", "/items/:id", "success", false},
		{"GET", "/missing/42", "unmatched", "rejected", false},
		{"GET", "/panic", "/panic", "failure", false},
		{"OPTIONS", "/items/42", "unmatched", "preflight", false},
		{"GET", "/items/42", "/items/:id", "canceled", true},
		{"GET", "/private", "/private", "rejected", false},
		{"UNEXPECTED", "/missing", "unmatched", "rejected", false},
	} {
		t.Run(tc.method+tc.path+tc.outcome, func(t *testing.T) {
			metrics := observability.NewMetrics()
			router := gin.New()
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			router.Use(observability.HandlerRoute, middleware.RequestLogger(logger, metrics, nil), middleware.Recovery(logger), middleware.CORS(nil))
			router.GET("/items/:id", func(c *gin.Context) { c.Status(http.StatusOK) })
			router.GET("/panic", func(c *gin.Context) {
				c.String(http.StatusOK, "committed")
				panic("test")
			})
			router.GET("/private", func(c *gin.Context) { c.AbortWithStatus(http.StatusUnauthorized) })
			req := httptest.NewRequest(tc.method, tc.path, nil)
			if tc.canceled {
				ctx, cancel := context.WithCancel(req.Context())
				cancel()
				req = req.WithContext(ctx)
			}
			metrics.WrapHTTP(router).ServeHTTP(httptest.NewRecorder(), req)
			recorder := httptest.NewRecorder()
			metrics.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))
			body := recorder.Body.String()
			method := tc.method
			if method == "UNEXPECTED" {
				method = "OTHER"
			}
			want := `http_server_handler_duration_seconds_count{method="` + method + `",outcome="` + tc.outcome + `",route="` + tc.route + `"} 1`
			if !strings.Contains(body, want+"\n") || strings.Count(body, "http_server_handler_duration_seconds_count{") != 1 ||
				!strings.Contains(body, `le="0.02"}`) || strings.Count(body, "http_request_duration_seconds_count{") != 1 {
				t.Fatalf("missing single observation or bucket for %s\n%s", want, body)
			}
		})
	}
}

func TestLayerMetricsRegistration(t *testing.T) {
	metrics := observability.NewMetrics()
	metrics.RegisterAuditDepth(func() int { return 3 })
	stats := func() sql.DBStats {
		return sql.DBStats{WaitCount: 2, WaitDuration: time.Second, InUse: 1, Idle: 1, OpenConnections: 2}
	}
	metrics.RegisterDBStats(stats, stats)
	recorder := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))
	for _, metric := range []string{
		`authz_cache_total{result="hit"} 0`, `authz_cache_total{result="miss"} 0`,
		"authz_enforce_duration_seconds_count 0", `redis_commands_total{operation="access.lookup"} 0`,
		`redis_batch_duration_seconds_count{operation="sv.check"} 0`, `redis_commands_total{operation="session.issue"} 0`,
		"audit_queue_dropped_total 0", `audit_queue_writes_total{kind="single",result="error"} 0`,
		`audit_queue_writes_total{kind="batch",result="success"} 0`, "audit_queue_depth 3",
		`db_pool_wait_count{pool="tenant"} 2`, `db_pool_wait_duration_seconds{pool="control"} 1`,
		`db_pool_in_use{pool="tenant"} 1`, `db_pool_idle{pool="control"} 1`, `db_pool_open{pool="tenant"} 2`,
	} {
		if !strings.Contains(recorder.Body.String(), metric+"\n") {
			t.Errorf("missing %s", metric)
		}
	}
}

func BenchmarkHandlerInstrumentation(b *testing.B) {
	gin.SetMode(gin.TestMode)
	for _, enabled := range []bool{false, true} {
		name := "baseline"
		if enabled {
			name = "instrumented"
		}
		b.Run(name, func(b *testing.B) {
			metrics := observability.NewMetrics()
			router := gin.New()
			if enabled {
				router.Use(observability.HandlerRoute)
			}
			router.GET("/items/:id", func(c *gin.Context) { c.Status(http.StatusNoContent) })
			var handler http.Handler = router
			if enabled {
				handler = metrics.WrapHTTP(handler)
			}
			req := httptest.NewRequest("GET", "/items/42", nil)
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			b.ReportAllocs()
			for b.Loop() {
				handler.ServeHTTP(w, req)
			}
		})
	}
}
