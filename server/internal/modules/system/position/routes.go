package position

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the position endpoints on the protected API group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/positions", h.List)
	api.GET("/positions/options", h.Options)
	api.POST("/positions", h.Create)
	api.PUT("/positions/:id", h.Update)
	api.DELETE("/positions/:id", h.Delete)
}
