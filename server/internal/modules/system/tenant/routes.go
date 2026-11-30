package tenant

import "github.com/gin-gonic/gin"

// RegisterRoutes mounts the tenant endpoints on the protected API group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/tenant-packages", h.ListPackages)
	api.POST("/tenant-packages", h.CreatePackage)
	api.PUT("/tenant-packages/:id", h.UpdatePackage)
	api.GET("/tenants", h.ListTenants)
	api.POST("/tenants", h.Create)
	api.PUT("/tenants/:id", h.Update)
}
