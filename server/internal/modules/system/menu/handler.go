package menu

import (
	"github.com/gin-gonic/gin"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/response"
)

// Handler adapts HTTP requests to the menu service.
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

// List returns the menu tree, or the flat list when flat=true is passed.
func (h *Handler) List(c *gin.Context) {
	menus, err := h.svc.List(c.Request.Context(), h.actor(c), c.Query("flat") == "true")
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toViews(menus))
}

// Get returns one menu node.
func (h *Handler) Get(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	node, err := h.svc.Get(c.Request.Context(), h.actor(c), id)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toView(node))
}

// Create inserts one menu node.
func (h *Handler) Create(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	var input MenuInput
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

// Update rewrites one menu node.
func (h *Handler) Update(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input MenuInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.Update(c.Request.Context(), h.actor(c), id, input); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

// Delete removes one menu node.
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

func toView(node Menu) MenuView {
	return MenuView{
		ID: node.ID, CreatedAt: node.CreatedAt, UpdatedAt: node.UpdatedAt,
		CreatedBy: node.CreatedBy, UpdatedBy: node.UpdatedBy, ParentID: node.ParentID,
		Type: node.Type, Code: node.Code, Name: node.Name, Path: node.Path, Component: node.Component,
		PermCode: node.PermCode, Icon: node.Icon, Sort: node.Sort, Visible: node.Visible,
		Status: node.Status, APIIDs: node.APIIDs, Children: toViews(node.Children),
	}
}

// toViews preserves a nil slice so an empty flat listing still serialises as
// null, matching the legacy handler, while the tree builder yields [].
func toViews(menus []Menu) []MenuView {
	if menus == nil {
		return nil
	}
	views := make([]MenuView, 0, len(menus))
	for _, node := range menus {
		views = append(views, toView(node))
	}
	return views
}
