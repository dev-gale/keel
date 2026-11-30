package position

import (
	"github.com/gin-gonic/gin"

	"keel/server/internal/modules/system/options"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/pagination"
	"keel/server/internal/shared/response"
)

// Handler adapts HTTP requests to the position service.
type Handler struct {
	svc       *Service
	dataScope *datascope.Resolver
}

func NewHandler(svc *Service, dataScope *datascope.Resolver) *Handler {
	return &Handler{svc: svc, dataScope: dataScope}
}

func (h *Handler) actor(c *gin.Context) Actor {
	principal := ginutil.Actor(c)
	return Actor{TenantID: ginutil.TenantID(c, 1), UserID: principal.UserID}
}

func (h *Handler) List(c *gin.Context) {
	query := listQuery{Keyword: c.Query("keyword"), Status: c.Query("status")}
	if err := query.Validate(); err != nil {
		response.Fail(c, err)
		return
	}
	p := pagination.Parse(c)
	page, err := h.svc.List(c.Request.Context(), h.actor(c), Filter{
		Keyword: query.Keyword, Status: query.Status, Page: p.Page, PageSize: p.PageSize,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := make([]View, 0, len(page.Items))
	for _, entry := range page.Items {
		views = append(views, toView(entry))
	}
	response.OK(c, response.PageData{Items: views, Total: page.Total, Page: p.Page, PageSize: p.PageSize})
}

func (h *Handler) Options(c *gin.Context) {
	query := options.Query{Keyword: c.Query("keyword"), CSV: c.Query("ids")}
	items, err := h.svc.Options(c.Request.Context(), h.actor(c), query)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, items)
}

func (h *Handler) Create(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	var input Input
	if !ginutil.BindJSON(c, &input) {
		return
	}
	id, err := h.svc.Create(c.Request.Context(), h.actor(c), input)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, IDView{ID: id})
}

func (h *Handler) Update(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input Input
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.Update(c.Request.Context(), h.actor(c), id, input); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) Delete(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), h.actor(c), id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func toView(entry Position) View {
	return View{
		ID: entry.ID, CreatedAt: entry.CreatedAt, UpdatedAt: entry.UpdatedAt,
		CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		Code: entry.Code, Name: entry.Name, Sort: entry.Sort, Status: entry.Status,
	}
}
