package job

import "github.com/gin-gonic/gin"

func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/jobs", h.List)
	api.POST("/jobs", h.Create)
	api.PUT("/jobs/:id", h.Update)
	api.DELETE("/jobs/:id", h.Delete)
	api.PUT("/jobs/:id/status", h.SetStatus)
	api.POST("/jobs/:id/trigger", h.Trigger)
	api.GET("/jobs/:id/runs", h.Runs)
	api.GET("/job-runs/:id", h.GetRun)
}
