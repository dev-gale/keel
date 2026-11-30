package job

import (
	"github.com/gin-gonic/gin"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/ginutil"
	"keel/server/internal/shared/pagination"
	"keel/server/internal/shared/response"
)

// Handler adapts HTTP requests to the job service.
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

func (h *Handler) scope(c *gin.Context) (Filter, bool) {
	scope, err := h.dataScope.RequestScope(c)
	if err != nil {
		response.Fail(c, err)
		return Filter{}, false
	}
	filter := Filter{}
	if !scope.All {
		condition, args := scope.UserCondition("scope_user")
		filter.ScopeCondition = condition
		filter.ScopeConditionArg = args
	}
	return filter, true
}

func (h *Handler) List(c *gin.Context) {
	query := listQuery{Name: c.Query("name"), Status: c.Query("status")}
	if err := query.Validate(); err != nil {
		response.Fail(c, err)
		return
	}
	filter, ok := h.scope(c)
	if !ok {
		return
	}
	p := pagination.Parse(c)
	filter.Page = p.Page
	filter.PageSize = p.PageSize
	filter.Name = query.Name
	filter.Status = query.Status
	page, err := h.svc.List(c.Request.Context(), h.actor(c), filter)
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

func (h *Handler) Create(c *gin.Context) {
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
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input Input
	if !ginutil.BindJSON(c, &input) {
		return
	}
	filter, ok := h.scope(c)
	if !ok {
		return
	}
	if err := h.svc.Update(c.Request.Context(), h.actor(c), id, input, filter); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) Delete(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	filter, ok := h.scope(c)
	if !ok {
		return
	}
	if err := h.svc.Delete(c.Request.Context(), h.actor(c), id, filter); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) SetStatus(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	var input StatusInput
	if !ginutil.BindJSON(c, &input) {
		return
	}
	filter, ok := h.scope(c)
	if !ok {
		return
	}
	if err := h.svc.SetStatus(c.Request.Context(), h.actor(c), id, input, filter); err != nil {
		response.Fail(c, err)
		return
	}
	response.OKNoData(c)
}

func (h *Handler) Trigger(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	filter, ok := h.scope(c)
	if !ok {
		return
	}
	actor := h.actor(c)
	if err := h.svc.TriggerIdempotency(c.Request.Context(), actor, c.GetHeader("Idempotency-Key")); err != nil {
		response.Fail(c, err)
		return
	}
	run, err := h.svc.Trigger(c.Request.Context(), actor, id, filter)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, toRunView(*run))
}

func (h *Handler) Runs(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	filter, ok := h.scope(c)
	if !ok {
		return
	}
	p := pagination.Parse(c)
	page, err := h.svc.ListRuns(c.Request.Context(), h.actor(c), id, filter, p.Page, p.PageSize)
	if err != nil {
		response.Fail(c, err)
		return
	}
	views := make([]RunView, 0, len(page.Items))
	for _, entry := range page.Items {
		views = append(views, toRunView(entry))
	}
	response.OK(c, response.PageData{Items: views, Total: page.Total, Page: p.Page, PageSize: p.PageSize})
}

func (h *Handler) GetRun(c *gin.Context) {
	id, ok := ginutil.ParseID(c)
	if !ok {
		return
	}
	filter, ok := h.scope(c)
	if !ok {
		return
	}
	run, err := h.svc.GetRun(c.Request.Context(), h.actor(c), id, filter)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.OK(c, toRunView(run))
}
func toView(entry Task) View {
	return View{
		ID: entry.ID, Name: entry.Name, JobType: entry.JobType, TargetKey: entry.TargetKey,
		ParamsJSON: entry.ParamsJSON, CronExpr: entry.CronExpr, TimeoutSeconds: entry.TimeoutSeconds,
		Status: entry.Status, CreatedAt: formatTime(entry.CreatedAt), NextRunAt: formatTimePtr(entry.NextRunAt),
	}
}

func toRunView(entry Run) RunView {
	return RunView{
		ID: entry.ID, JobID: entry.JobID, JobName: entry.JobName, TriggerType: entry.TriggerType,
		ScheduledAt: formatTimePtr(entry.ScheduledAt), StartedAt: formatTime(entry.StartedAt),
		FinishedAt: formatTimePtr(entry.FinishedAt), Status: entry.Status, DurationMS: entry.DurationMS,
		ErrorMessage: entry.ErrorMessage, RequestID: entry.RequestID,
	}
}
