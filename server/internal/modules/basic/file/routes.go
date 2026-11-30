package file

import "github.com/gin-gonic/gin"

func (h *Handler) RegisterRoutes(api, protected *gin.RouterGroup) {
	api.GET("/files/:id/download", h.Download)
	protected.GET("/files", h.List)
	protected.POST("/files", h.Upload)
	protected.POST("/files/:id/download-ticket", h.IssueDownloadTicket)
	protected.POST("/files/rescan-all", h.RescanAll)
	protected.POST("/files/:id/rescan", h.Rescan)
	protected.DELETE("/files/:id", h.Delete)
}
