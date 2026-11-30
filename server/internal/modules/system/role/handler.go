package role

import (
	"strings"

	"github.com/gin-gonic/gin"

	"keel/server/internal/modules/system/options"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/pagination"
	"keel/server/internal/shared/response"
)

// Handler adapts HTTP requests to the role service.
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

func (h *Handler) List(c *gin.Context) {
	p := pagination.Parse(c)
	page, err := h.svc.List(c.Request.Context(), h.actor(c),
		strings.TrimSpace(c.Query("keyword")), c.Query("status"), p.Page, p.PageSize)
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := make([]View, 0, len(page.Items))
	for _, entry := range page.Items {
		views = append(views, listView(entry))
	}
	response.OK(c, response.PageData{Items: views, Total: page.Total, Page: p.Page, PageSize: p.PageSize})
}

func (h *Handler) Get(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	detail, err := h.svc.Get(c.Request.Context(), h.actor(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, detailView(detail))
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

func (h *Handler) SetStatus(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input StatusInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.SetStatus(c.Request.Context(), h.actor(c), id, input); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) AssignMenus(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input MenuIDsInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.AssignMenus(c.Request.Context(), h.actor(c), id, input); err != nil {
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

func listView(entry Role) View {
	return View{
		ID: entry.ID, CreatedAt: entry.CreatedAt, UpdatedAt: entry.UpdatedAt,
		CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy, Code: entry.Code, Name: entry.Name,
		DataScope: entry.DataScope, Status: entry.Status, UserCount: entry.UserCount,
	}
}

func detailView(entry RoleDetail) View {
	view := listView(entry.Role)
	view.MenuIDs = entry.MenuIDs
	view.OrgIDs = entry.OrgIDs
	return view
}
