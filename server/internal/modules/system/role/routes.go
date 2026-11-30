package role

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the role endpoints on the protected API group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/roles", h.List)
	api.GET("/roles/options", h.Options)
	api.GET("/roles/:id", h.Get)
	api.POST("/roles", h.Create)
	api.PUT("/roles/:id", h.Update)
	api.PUT("/roles/:id/status", h.SetStatus)
	api.DELETE("/roles/:id", h.Delete)
	api.PUT("/roles/:id/menus", h.AssignMenus)
}
