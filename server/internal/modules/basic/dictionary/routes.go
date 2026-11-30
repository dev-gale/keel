package dictionary

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the dictionary endpoints on the protected API group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/dict-types", h.ListTypes)
	api.POST("/dict-types", h.CreateType)
	api.PUT("/dict-types/:id", h.UpdateType)
	api.DELETE("/dict-types/:id", h.DeleteType)
	api.GET("/dict-items", h.ListItems)
	api.POST("/dict-items", h.CreateItem)
	api.PUT("/dict-items/:id", h.UpdateItem)
	api.DELETE("/dict-items/:id", h.DeleteItem)
	api.GET("/dicts/:code", h.GetByCode)
}
