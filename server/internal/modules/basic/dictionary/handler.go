package dictionary

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/pagination"
	"keel/server/internal/shared/response"
)

// Handler adapts HTTP requests to the dictionary service.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) actor(c *gin.Context) Actor {
	principal := ginutil.Actor(c)
	return Actor{UserID: principal.UserID, TenantID: ginutil.TenantID(c, 1)}
}

func (h *Handler) ListTypes(c *gin.Context) {
	query := typeListQuery{
		Keyword: c.Query("keyword"), Code: c.Query("code"), Name: c.Query("name"), Status: c.Query("status"),
	}
	if err := query.Validate(); err != nil {
		response.Fail(c, err)
		return
	}
	p := pagination.Parse(c)
	page, err := h.svc.ListTypes(c.Request.Context(), h.actor(c), TypeFilter{
		Keyword: query.Keyword, Code: query.Code, Name: query.Name, Status: query.Status,
		Page: p.Page, PageSize: p.PageSize,
	})
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := make([]TypeView, 0, len(page.Items))
	for _, entry := range page.Items {
		views = append(views, typeView(entry))
	}
	response.OK(c, response.PageData{Items: views, Total: page.Total, Page: p.Page, PageSize: p.PageSize})
}

func (h *Handler) CreateType(c *gin.Context) {
	var input TypeInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	id, err := h.svc.CreateType(c.Request.Context(), h.actor(c), input)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, IDView{ID: id})
}

func (h *Handler) UpdateType(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input TypeInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.UpdateType(c.Request.Context(), h.actor(c), id, input); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) DeleteType(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteType(c.Request.Context(), h.actor(c), id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) ListItems(c *gin.Context) {
	p := pagination.Parse(c)
	typeID, _ := strconv.ParseInt(c.Query("dict_type_id"), 10, 64)
	page, err := h.svc.ListItems(c.Request.Context(), h.actor(c), typeID, p.Page, p.PageSize)
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := make([]ItemView, 0, len(page.Items))
	for _, entry := range page.Items {
		views = append(views, ToItemView(entry))
	}
	response.OK(c, response.PageData{Items: views, Total: page.Total, Page: p.Page, PageSize: p.PageSize})
}

func (h *Handler) CreateItem(c *gin.Context) {
	var input ItemInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	id, err := h.svc.CreateItem(c.Request.Context(), h.actor(c), input)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, IDView{ID: id})
}

func (h *Handler) UpdateItem(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input ItemInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.UpdateItem(c.Request.Context(), h.actor(c), id, input); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) DeleteItem(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteItem(c.Request.Context(), h.actor(c), id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) GetByCode(c *gin.Context) {
	query := byCodeQuery{BypassCache: c.Query("bypass_cache")}
	if err := query.Validate(); err != nil {
		response.Fail(c, err)
		return
	}
	items, err := h.svc.EnabledByCode(c.Request.Context(), h.actor(c), c.Param("code"), query.BypassCache == "true")
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := make([]ItemView, 0, len(items))
	for _, entry := range items {
		views = append(views, ToItemView(entry))
	}
	response.OK(c, views)
}

func typeView(entry Type) TypeView {
	return TypeView{
		ID: entry.ID, Code: entry.Code, Name: entry.Name, Status: entry.Status,
		CreatedAt: entry.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt: entry.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func ToItemView(entry Item) ItemView {
	return ItemView{
		ID: entry.ID, DictTypeID: entry.DictTypeID, Label: entry.Label, Value: entry.Value,
		Color: entry.Color, Sort: entry.Sort, Status: entry.Status,
	}
}
