package api

import (
	"strings"

	"github.com/gin-gonic/gin"

	"keel/server/internal/modules/system/options"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/pagination"
	"keel/server/internal/shared/response"
)

// Handler adapts HTTP requests to the API catalogue service.
type Handler struct {
	svc       *Service
	dataScope *datascope.Resolver
}

func NewHandler(svc *Service, dataScope *datascope.Resolver) *Handler {
	return &Handler{svc: svc, dataScope: dataScope}
}

func (h *Handler) actor(c *gin.Context) Actor {
	principal := ginutil.Actor(c)
	return Actor{UserID: principal.UserID, TenantID: ginutil.TenantID(c, 1)}
}

// List serves the paginated endpoint catalogue.
func (h *Handler) List(c *gin.Context) {
	query := listQuery{Keyword: strings.TrimSpace(c.Query("keyword")), Method: c.Query("method"), Status: c.Query("status")}
	if err := query.Validate(); err != nil {
		response.Fail(c, err)
		return
	}
	p := pagination.Parse(c)
	page, err := h.svc.List(c.Request.Context(), h.actor(c), Filter{
		Keyword: query.Keyword, Method: query.Method, Status: query.Status,
		Page: p.Page, PageSize: p.PageSize,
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

// Create registers one endpoint.
func (h *Handler) Create(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	var input APIInput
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

// Update rewrites one endpoint.
func (h *Handler) Update(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input APIInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.Update(c.Request.Context(), h.actor(c), id, input); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

// Delete removes one endpoint and its menu relations.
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

func toView(entry API) View {
	return View{
		ID: entry.ID, CreatedAt: entry.CreatedAt, UpdatedAt: entry.UpdatedAt,
		CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		Method: entry.Method, Path: entry.Path, Name: entry.Name,
		GroupName: entry.GroupName, Status: entry.Status,
	}
}
