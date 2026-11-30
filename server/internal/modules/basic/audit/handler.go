package audit

import (
	"github.com/gin-gonic/gin"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/pagination"
	"keel/server/internal/shared/response"
)

type Handler struct {
	svc       *Service
	dataScope *datascope.Resolver
}

func NewHandler(svc *Service, dataScope *datascope.Resolver) *Handler {
	return &Handler{svc: svc, dataScope: dataScope}
}

func (h *Handler) List(c *gin.Context) {
	p := pagination.Parse(c)
	query := logListQuery{
		LogFilter: LogFilter{
			Type: c.Query("type"), Result: c.Query("result"), Username: c.Query("username"),
			Module: c.Query("module"), Action: c.Query("action"), RequestID: c.Query("request_id"),
			Method: c.Query("method"), RoutePath: c.Query("route_path"), Page: p.Page, PageSize: p.PageSize,
		},
		logTimeQuery: logTimeQuery{StartAt: c.Query("start_at"), EndAt: c.Query("end_at")},
		success:      c.Query("success"), mine: c.Query("mine"),
	}
	if err := query.Validate(); err != nil {
		response.Fail(c, err)
		return
	}

	scope, err := h.dataScope.RequestScope(c)
	if err != nil {
		response.Fail(c, err)
		return
	}
	principal := ginutil.Actor(c)
	actor := Actor{TenantID: principal.TenantID, UserID: principal.UserID, Scope: scope}
	page, err := h.svc.List(c.Request.Context(), actor, query.LogFilter)
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := make([]LogView, 0, len(page.Items))
	for _, entry := range page.Items {
		views = append(views, ToLogView(entry))
	}
	response.OK(c, response.PageData{Items: views, Total: page.Total, Page: p.Page, PageSize: p.PageSize})
}
