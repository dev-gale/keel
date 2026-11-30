package audit

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"keel/server/internal/platform/middleware"
	"keel/server/internal/shared/contextx"
)

// Middleware records the final request status after the inner recovery handler.
func (s *Service) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()

		ctx := c.Request.Context()
		principal, _ := contextx.PrincipalFrom(ctx)
		route := middleware.LogRoute(c)
		status := c.Writer.Status()
		entry := LogEntry{
			Type: TypeRequest, TenantID: principal.TenantID, UserID: principal.UserID, Username: principal.Username,
			RequestID: contextx.RequestID(ctx), Method: c.Request.Method, RoutePath: route,
			Status: status, StatusCode: status, LatencyMS: time.Since(start).Milliseconds(), Result: resultForStatus(status),
		}
		entry.CreatedAt = start
		if middleware.RecoveredPanic(c) {
			entry.Result = ResultFailed
		}
		s.enqueue(entry)

		if isMutation(c.Request.Method) && !strings.HasPrefix(c.Request.URL.Path, "/api/v1/auth/") && route != "/mcp" && route != "unmatched" {
			module, action := classify(route)
			entry.Type = TypeOperation
			entry.Module, entry.Action = module, action
			entry.TargetType, entry.TargetID = module, c.Param("id")
			s.enqueue(entry)
		}
	}
}

func resultForStatus(status int) string {
	switch {
	case status >= 200 && status <= 299:
		return ResultSucceeded
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return ResultDenied
	default:
		return ResultFailed
	}
}

func isMutation(method string) bool {
	return method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch || method == http.MethodDelete
}

func classify(route string) (string, string) {
	parts := strings.Split(strings.TrimPrefix(route, "/api/v1/"), "/")
	module := parts[0]
	action := "change"
	switch parts[len(parts)-1] {
	case "roles", "menus", "status", "reset-password", "revoke-sessions", "trigger", "runs", "password":
		action = parts[len(parts)-1]
	}
	return module, action
}
