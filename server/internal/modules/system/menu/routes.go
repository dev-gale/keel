package menu

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the menu endpoints on the protected API group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/menus", h.List)
	api.GET("/menus/:id", h.Get)
	api.POST("/menus", h.Create)
	api.PUT("/menus/:id", h.Update)
	api.DELETE("/menus/:id", h.Delete)
}
