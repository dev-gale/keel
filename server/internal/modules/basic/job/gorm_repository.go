package job

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/shared/apperror"
)

// GormRepository is the GORM-backed job Repository.
type GormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func scopeJobs(query *gorm.DB, filter Filter) *gorm.DB {
	if filter.ScopeCondition == "" {
		return query
	}
	return query.Where("EXISTS (SELECT 1 FROM sys_users scope_user WHERE scope_user.id = sys_jobs.created_by AND ("+
		filter.ScopeCondition+"))", filter.ScopeConditionArg...)
}

func (r *GormRepository) List(ctx context.Context, filter Filter) (Page, error) {
	query := scopeJobs(r.db.WithContext(ctx).Model(&model.Job{}).Where("sys_jobs.tenant_id = ?", filter.TenantID), filter)
	if filter.Name != "" {
		query = query.Where("sys_jobs.name ILIKE ?", "%"+filter.Name+"%")
	}
	if filter.Status != "" {
		query = query.Where("sys_jobs.status = ?", filter.Status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return Page{}, err
	}
	var rows []model.Job
	if err := query.Order("sys_jobs.id DESC").Offset((filter.Page - 1) * filter.PageSize).Limit(filter.PageSize).Find(&rows).Error; err != nil {
		return Page{}, err
	}
	items := make([]Task, 0, len(rows))
	for _, row := range rows {
		items = append(items, toTask(row))
	}
	return Page{Items: items, Total: total}, nil
}

func (r *GormRepository) Get(ctx context.Context, tenantID, id int64) (Task, error) {
	var row model.Job
	if err := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).First(&row).Error; err != nil {
		return Task{}, jobError(err)
	}
	return toTask(row), nil
}

func (r *GormRepository) GetScoped(ctx context.Context, tenantID, id int64, filter Filter) (Task, error) {
	var row model.Job
	query := scopeJobs(r.db.WithContext(ctx).Model(&model.Job{}).
		Where("sys_jobs.id = ? AND sys_jobs.tenant_id = ?", id, tenantID), filter)
	if err := query.First(&row).Error; err != nil {
		return Task{}, jobError(err)
	}
	return toTask(row), nil
}

func (r *GormRepository) Create(ctx context.Context, entry *Task) error {
	row := model.Job{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		Name: entry.Name, JobType: entry.JobType, TargetKey: entry.TargetKey, ParamsJSON: entry.ParamsJSON,
		CronExpr: entry.CronExpr, TimeoutSeconds: entry.TimeoutSeconds, Status: entry.Status,
	}
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return jobError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *GormRepository) Update(ctx context.Context, entry Task) error {
	result := r.db.WithContext(ctx).Model(&model.Job{}).Where("id = ? AND tenant_id = ?", entry.ID, entry.TenantID).
		Updates(map[string]any{
			"name": entry.Name, "job_type": entry.JobType, "target_key": entry.TargetKey,
			"params_json": entry.ParamsJSON, "cron_expr": entry.CronExpr,
			"timeout_seconds": entry.TimeoutSeconds, "status": entry.Status, "updated_by": entry.UpdatedBy,
		})
	if result.Error != nil {
		return jobError(result.Error)
	}
	if result.RowsAffected == 0 {
		return jobNotFound()
	}
	return nil
}

func (r *GormRepository) Delete(ctx context.Context, tenantID, id int64) error {
	result := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&model.Job{})
	if result.Error != nil {
		return jobError(result.Error)
	}
	if result.RowsAffected == 0 {
		return jobNotFound()
	}
	return nil
}

func (r *GormRepository) SetStatus(ctx context.Context, tenantID, id int64, status string, actorID int64) (int64, error) {
	result := r.db.WithContext(ctx).Model(&model.Job{}).Where("id = ? AND tenant_id = ?", id, tenantID).
		Updates(map[string]any{"status": status, "updated_by": actorID})
	if result.Error != nil {
		return 0, jobError(result.Error)
	}
	return result.RowsAffected, nil
}

func (r *GormRepository) ListEnabled(ctx context.Context) ([]Task, error) {
	var rows []model.Job
	if err := r.db.WithContext(ctx).Where("status = 'enabled'").Find(&rows).Error; err != nil {
		return nil, err
	}
	tasks := make([]Task, 0, len(rows))
	for _, row := range rows {
		tasks = append(tasks, toTask(row))
	}
	return tasks, nil
}

func (r *GormRepository) CreateRun(ctx context.Context, run *Run) error {
	row := model.JobRun{
		Base:     model.Base{CreatedAt: time.Now()},
		TenantID: run.TenantID, JobID: run.JobID, JobName: run.JobName, TriggerType: run.TriggerType,
		ScheduledAt: run.ScheduledAt, StartedAt: run.StartedAt, FinishedAt: run.FinishedAt,
		Status: run.Status, DurationMS: run.DurationMS, ErrorMessage: run.ErrorMessage, RequestID: run.RequestID,
	}
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return err
	}
	run.ID = row.ID
	return nil
}

func (r *GormRepository) UpdateRun(ctx context.Context, run Run) error {
	return r.db.WithContext(ctx).Model(&model.JobRun{}).Where("id = ?", run.ID).Updates(map[string]any{
		"finished_at": run.FinishedAt, "status": run.Status, "duration_ms": run.DurationMS,
		"error_message": run.ErrorMessage,
	}).Error
}

func (r *GormRepository) ListRuns(ctx context.Context, filter RunFilter) (RunPage, error) {
	query := r.db.WithContext(ctx).Model(&model.JobRun{}).
		Where("tenant_id = ? AND job_id = ?", filter.TenantID, filter.JobID)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return RunPage{}, err
	}
	var rows []model.JobRun
	if err := query.Order("started_at DESC, id DESC").Offset((filter.Page - 1) * filter.PageSize).Limit(filter.PageSize).Find(&rows).Error; err != nil {
		return RunPage{}, err
	}
	items := make([]Run, 0, len(rows))
	for _, row := range rows {
		items = append(items, toRun(row))
	}
	return RunPage{Items: items, Total: total}, nil
}

func (r *GormRepository) GetRun(ctx context.Context, tenantID, id int64) (Run, error) {
	var row model.JobRun
	if err := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).First(&row).Error; err != nil {
		return Run{}, jobError(err)
	}
	return toRun(row), nil
}

func toTask(row model.Job) Task {
	return Task{
		ID: row.ID, TenantID: row.TenantID, Name: row.Name, JobType: row.JobType, TargetKey: row.TargetKey,
		ParamsJSON: row.ParamsJSON, CronExpr: row.CronExpr, TimeoutSeconds: row.TimeoutSeconds,
		Status: row.Status, CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func toRun(row model.JobRun) Run {
	return Run{
		ID: row.ID, TenantID: row.TenantID, JobID: row.JobID, JobName: row.JobName,
		TriggerType: row.TriggerType, ScheduledAt: row.ScheduledAt, StartedAt: row.StartedAt,
		FinishedAt: row.FinishedAt, Status: row.Status, DurationMS: row.DurationMS,
		ErrorMessage: row.ErrorMessage, RequestID: row.RequestID, CreatedAt: row.CreatedAt,
	}
}

func jobError(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return jobNotFound()
	}
	return database.DBError(err)
}

func jobNotFound() error { return apperror.NotFound("job not found") }
