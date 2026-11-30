package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/trace"

	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/payload"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
	"keel/server/internal/shared/response"
)

func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := strings.TrimSpace(c.GetHeader("X-Request-ID"))
		if id == "" || len(id) > 100 {
			id = uuid.NewString()
		}
		ctx := contextx.WithRequestID(c.Request.Context(), id)
		c.Request = c.Request.WithContext(ctx)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}

const recoveredPanicKey = "middleware.recovered_panic"

func RecoveredPanic(c *gin.Context) bool {
	return c.GetBool(recoveredPanicKey)
}

func Recovery(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				c.Set(recoveredPanicKey, true)
				observability.MarkHandlerPanic(c.Request.Context())
				logger.Error("panic recovered", "panic", recovered, "request_id", contextx.RequestID(c.Request.Context()), "stack", string(debug.Stack()))
				response.Fail(c, apperror.Internal(nil))
			}
		}()
		c.Next()
	}
}

func CORS(origins []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		allowed[origin] = struct{}{}
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if _, ok := allowed[origin]; ok {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Vary", "Origin")
			headers := "Authorization, Content-Type, X-Request-ID, Idempotency-Key, " + payload.Header
			if c.Request.URL.Path == "/mcp" {
				headers += ", MCP-Protocol-Version"
			}
			c.Header("Access-Control-Allow-Headers", headers)
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			c.Header("Access-Control-Expose-Headers", "X-Request-ID, Content-Disposition, "+payload.Header)
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

type RequestRecordFunc func(requestID, method, route string, status int, latencyMS int64, ip string, errorCode int)

// LogRoute excludes request paths and query values, including download tickets.
func LogRoute(c *gin.Context) string {
	if route := c.FullPath(); route != "" {
		return route
	}
	return "unmatched"
}

// CanonicalDownloadPath avoids Gin logging the full ticket URL during a trailing-slash redirect.
func CanonicalDownloadPath(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			tail, hasPrefix := strings.CutPrefix(r.URL.Path, "/api/v1/files/")
			id, hasSuffix := strings.CutSuffix(tail, "/download/")
			if hasPrefix && hasSuffix && id != "" && !strings.Contains(id, "/") {
				r = r.Clone(r.Context())
				r.URL.Path = strings.TrimSuffix(r.URL.Path, "/")
				r.URL.RawPath = ""
			}
		}
		next.ServeHTTP(w, r)
	})
}

func RequestLogger(logger *slog.Logger, metrics *observability.Metrics, record RequestRecordFunc) gin.HandlerFunc {
	const sampleEvery = 10
	const slowRequest = 100 * time.Millisecond
	var successfulReads atomic.Uint64
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		duration := time.Since(start)
		route := LogRoute(c)
		ctx := c.Request.Context()
		status, method := c.Writer.Status(), c.Request.Method
		level := slog.LevelInfo
		panicRecovered := RecoveredPanic(c)
		if status >= 500 || duration >= slowRequest || panicRecovered {
			level = slog.LevelWarn
		}
		sample := status >= 200 && status < 300 && level == slog.LevelInfo &&
			(method == http.MethodGet || method == http.MethodHead) &&
			!strings.HasPrefix(route, "/api/v1/auth/")
		if logger.Enabled(ctx, level) && (!sample || (successfulReads.Add(1)-1)%sampleEvery == 0) {
			principal, _ := contextx.PrincipalFrom(ctx)
			attrs := []any{
				"request_id", contextx.RequestID(ctx), "method", method, "route", route,
				"status", status, "latency_ms", duration.Milliseconds(), "user_id", principal.UserID,
			}
			if spanContext := trace.SpanContextFromContext(ctx); spanContext.IsValid() {
				attrs = append(attrs, "trace_id", spanContext.TraceID().String(), "span_id", spanContext.SpanID().String())
			}
			logger.Log(ctx, level, "http request", attrs...)
		}
		if metrics != nil {
			metrics.ObserveHTTP(method, route, status, duration)
		}
		if record != nil && !strings.HasPrefix(c.Request.URL.Path, "/health") {
			errorCode := 0
			if c.Writer.Status() >= 400 {
				errorCode = c.Writer.Status() * 100
			}
			record(contextx.RequestID(c.Request.Context()), c.Request.Method, route, c.Writer.Status(), duration.Milliseconds(), c.ClientIP(), errorCode)
		}
	}
}
