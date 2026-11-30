// Package ginutil holds the small Gin helpers shared by every module handler.
// It exists so submodules never duplicate request parsing or principal lookup.
package ginutil

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
	"keel/server/internal/shared/response"
)

// BindJSON decodes the request body into target. Validation is intentionally
// not performed here: each DTO exposes an explicit Validate method instead of
// struct-tag validation.
func BindJSON(c *gin.Context, target any) bool {
	if err := c.ShouldBindJSON(target); err != nil {
		response.Fail(c, apperror.Invalid("invalid request body"))
		return false
	}
	return true
}

// ParseID reads the :id path parameter as a positive int64.
func ParseID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		response.Fail(c, apperror.Invalid("invalid id"))
		return 0, false
	}
	return id, true
}

// Actor returns the authenticated principal of the current request.
func Actor(c *gin.Context) contextx.Principal {
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	return principal
}

// TenantID returns the principal tenant, falling back to defaultTenant when
// the request has no tenant-scoped principal.
func TenantID(c *gin.Context, defaultTenant int64) int64 {
	principal, ok := contextx.PrincipalFrom(c.Request.Context())
	if ok && principal.TenantID != 0 {
		return principal.TenantID
	}
	return defaultTenant
}
