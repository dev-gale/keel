package org

import (
	"github.com/gin-gonic/gin"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/response"
)

// Handler adapts HTTP requests to the organization service.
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

func (h *Handler) scope(c *gin.Context) (datascope.Scope, bool) {
	scope, err := h.dataScope.RequestScope(c)
	if err != nil {
		response.Fail(c, err)
		return scope, false
	}
	return scope, true
}

func (h *Handler) List(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	entries, err := h.svc.List(c.Request.Context(), h.actor(c), scope)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toViews(entries))
}

func (h *Handler) Create(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	var input Input
	if !ginutil.BindJSON(c, &input) {
		return
	}
	id, err := h.svc.Create(c.Request.Context(), h.actor(c), scope, input)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, IDView{ID: id})
}

func (h *Handler) Update(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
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
	if err := h.svc.Update(c.Request.Context(), h.actor(c), scope, id, input); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) Delete(c *gin.Context) {
	scope, ok := h.scope(c)
	if !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), h.actor(c), scope, id); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func toViews(entries []Org) []View {
	views := make([]View, 0, len(entries))
	for _, entry := range entries {
		views = append(views, toView(entry))
	}
	return views
}

func toView(entry Org) View {
	view := View{
		ID: entry.ID, CreatedAt: entry.CreatedAt, UpdatedAt: entry.UpdatedAt,
		CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		ParentID: entry.ParentID, Name: entry.Name, Code: entry.Code,
		Sort: entry.Sort, Status: entry.Status,
	}
	if len(entry.Children) > 0 {
		view.Children = toViews(entry.Children)
	}
	return view
}
