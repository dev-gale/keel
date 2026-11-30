package api

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the API catalogue endpoints on the protected group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/apis", h.List)
	api.GET("/apis/options", h.Options)
	api.POST("/apis", h.Create)
	api.PUT("/apis/:id", h.Update)
	api.DELETE("/apis/:id", h.Delete)
}
