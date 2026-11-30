package datascope

import (
	"github.com/gin-gonic/gin"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
	"keel/server/internal/shared/response"
)

const scopeContextKey = "request_data_scope"

// RequestScope resolves the data scope once per request and caches it on the
// Gin context so sibling handlers never repeat the lookup.
func (r *Resolver) RequestScope(c *gin.Context) (Scope, error) {
	if value, ok := c.Get(scopeContextKey); ok {
		if scope, valid := value.(Scope); valid {
			return scope, nil
		}
	}
	principal, _ := contextx.PrincipalFrom(c.Request.Context())
	scope, err := r.Resolve(c.Request.Context(), principal)
	if err != nil {
		return scope, err
	}
	c.Set(scopeContextKey, scope)
	return scope, nil
}

// RequireAllDataScope enforces unrestricted data access for administrative
// operations and writes the failure response when the scope is narrower.
func (r *Resolver) RequireAllDataScope(c *gin.Context) (Scope, bool) {
	scope, err := r.RequestScope(c)
	if err != nil {
		response.Fail(c, err)
		return scope, false
	}
	if !scope.All {
		response.Fail(c, apperror.Forbidden("data scope does not permit this operation"))
		return scope, false
	}
	return scope, true
}
