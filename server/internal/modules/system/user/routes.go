package user

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the user endpoints on the protected API group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/users", h.List)
	api.GET("/users/:id", h.Get)
	api.POST("/users", h.Create)
	api.PUT("/users/:id", h.Update)
	api.DELETE("/users/:id", h.Delete)
	api.PUT("/users/:id/roles", h.AssignRoles)
	api.PUT("/users/:id/status", h.SetStatus)
	api.POST("/users/:id/reset-password", h.ResetPassword)
	api.POST("/users/:id/revoke-sessions", h.RevokeSessions)
	api.POST("/users/:id/mfa/reset", h.ResetMFA)
}
