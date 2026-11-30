package tenant

import (
	"github.com/gin-gonic/gin"

	"keel/server/internal/platform/database"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/response"
)

// Handler adapts HTTP requests to the tenant service.
type Handler struct {
	svc       *Service
	dataScope *datascope.Resolver
}

func NewHandler(svc *Service, dataScope *datascope.Resolver) *Handler {
	return &Handler{svc: svc, dataScope: dataScope}
}

// platformContext runs the request against the control connection so platform
// rows bypass tenant RLS.
func platformContext(c *gin.Context) {
	c.Request = c.Request.WithContext(database.WithControl(c.Request.Context()))
}

func (h *Handler) actor(c *gin.Context) Actor {
	principal := ginutil.Actor(c)
	return Actor{UserID: principal.UserID, TenantID: ginutil.TenantID(c, 1), IsSuper: principal.IsSuper}
}

func (h *Handler) ListPackages(c *gin.Context) {
	platformContext(c)
	items, err := h.svc.ListPackages(c.Request.Context(), h.actor(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := make([]PackageView, 0, len(items))
	for _, entry := range items {
		views = append(views, PackageView{
			ID: entry.ID, Name: entry.Name, Code: entry.Code,
			LimitsJSON: entry.LimitsJSON, Status: entry.Status,
		})
	}
	response.OK(c, views)
}

func (h *Handler) CreatePackage(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	platformContext(c)
	var input PackageInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	id, err := h.svc.CreatePackage(c.Request.Context(), h.actor(c), input)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, IDView{ID: id})
}

func (h *Handler) UpdatePackage(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	platformContext(c)
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input PackageInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.UpdatePackage(c.Request.Context(), h.actor(c), id, input); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) ListTenants(c *gin.Context) {
	platformContext(c)
	items, err := h.svc.ListTenants(c.Request.Context(), h.actor(c))
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := make([]TenantView, 0, len(items))
	for _, entry := range items {
		view := TenantView{
			ID: entry.ID, Name: entry.Name, Code: entry.Code,
			PackageID: entry.PackageID, Status: entry.Status,
		}
		if entry.ExpiresAt != nil {
			formatted := entry.ExpiresAt.Format("2006-01-02 15:04:05")
			view.ExpiresAt = &formatted
		}
		views = append(views, view)
	}
	response.OK(c, views)
}

func (h *Handler) Create(c *gin.Context) {
	platformContext(c)
	var input CreateInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	result, err := h.svc.Create(c.Request.Context(), h.actor(c), input)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, CreateView{ID: result.ID, Code: result.Code, AdminUsername: result.AdminUsername})
}

func (h *Handler) Update(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	platformContext(c)
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input TenantInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	if err := h.svc.UpdateTenant(c.Request.Context(), h.actor(c), id, input); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}
