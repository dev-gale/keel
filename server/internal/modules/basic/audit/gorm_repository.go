package audit

import (
	"context"
	"time"

	"gorm.io/gorm"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
)

type GormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) Create(ctx context.Context, entry LogEntry) error {
	row := model.SysLog(entry)
	return r.db.WithContext(ctx).Create(&row).Error
}

func (r *GormRepository) CreateBatch(ctx context.Context, entries []LogEntry) error {
	rows := make([]model.SysLog, len(entries))
	for i, entry := range entries {
		rows[i] = model.SysLog(entry)
	}
	return r.db.WithContext(ctx).Create(&rows).Error
}

func (r *GormRepository) List(ctx context.Context, filter LogFilter) (LogPage, error) {
	query := r.db.WithContext(ctx).Model(&model.SysLog{}).
		Where("(sys_logs.tenant_id = ? OR sys_logs.tenant_id = 0)", filter.TenantID)
	if !filter.Scope.All {
		userCondition, userArgs := filter.Scope.ExistsUserCondition("sys_logs.user_id")
		loginCondition, loginArgs := filter.Scope.UserCondition("scope_user")
		// Use a semi-join so reused usernames cannot duplicate log rows.
		loginMatch := "EXISTS (SELECT 1 FROM sys_users scope_user WHERE scope_user.username = sys_logs.username AND scope_user.tenant_id = sys_logs.tenant_id AND " + loginCondition + ")"
		switch filter.Type {
		case TypeLogin:
			query = query.Where(loginMatch, loginArgs...)
		case TypeOperation, TypeRequest:
			query = query.Where(userCondition, userArgs...)
		default:
			args := append(userArgs, loginArgs...)
			query = query.Where("((sys_logs.type <> 'login' AND "+userCondition+") OR (sys_logs.type = 'login' AND "+loginMatch+"))", args...)
		}
	}
	if filter.Mine {
		query = query.Where("sys_logs.user_id = ?", filter.UserID)
	}
	if filter.Type != "" {
		query = query.Where("sys_logs.type = ?", filter.Type)
	}
	if filter.Result != "" {
		query = query.Where("sys_logs.result = ?", filter.Result)
	}
	if filter.Username != "" {
		query = query.Where("sys_logs.username ILIKE ?", "%"+filter.Username+"%")
	}
	if filter.Module != "" {
		query = query.Where("sys_logs.module = ?", filter.Module)
	}
	if filter.Action != "" {
		query = query.Where("sys_logs.action = ?", filter.Action)
	}
	if filter.RequestID != "" {
		query = query.Where("sys_logs.request_id = ?", filter.RequestID)
	}
	if filter.Method != "" {
		query = query.Where("sys_logs.method = ?", filter.Method)
	}
	if filter.RoutePath != "" {
		query = query.Where("sys_logs.route_path ILIKE ?", "%"+filter.RoutePath+"%")
	}
	if filter.Success != nil {
		query = query.Where("sys_logs.type = ? AND sys_logs.success = ?", TypeLogin, *filter.Success)
	}
	if filter.StartAt != nil {
		query = query.Where("sys_logs.created_at >= ?", *filter.StartAt)
	}
	if filter.EndAt != nil {
		query = query.Where("sys_logs.created_at <= ?", *filter.EndAt)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return LogPage{}, database.DBError(err)
	}
	var rows []model.SysLog
	if err := query.Order("sys_logs.created_at DESC, sys_logs.id DESC").
		Offset((filter.Page - 1) * filter.PageSize).Limit(filter.PageSize).Find(&rows).Error; err != nil {
		return LogPage{}, database.DBError(err)
	}
	items := make([]LogEntry, 0, len(rows))
	for _, row := range rows {
		items = append(items, LogEntry(row))
	}
	return LogPage{Items: items, Total: total}, nil
}

func (r *GormRepository) DeleteBefore(ctx context.Context, logType string, before time.Time, batch int) (int64, error) {
	db := r.db.WithContext(ctx)
	rows := db.Model(&model.SysLog{}).Select("id").
		Where("type = ? AND created_at < ?", logType, before).
		Order("created_at ASC, id ASC").Limit(batch)
	result := db.Where("id IN (?)", rows).Delete(&model.SysLog{})
	return result.RowsAffected, result.Error
}
