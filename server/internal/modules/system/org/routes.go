package org

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the organization endpoints on the protected API group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/orgs", h.List)
	api.POST("/orgs", h.Create)
	api.PUT("/orgs/:id", h.Update)
	api.DELETE("/orgs/:id", h.Delete)
}
