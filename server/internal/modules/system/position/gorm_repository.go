package position

import (
	"context"

	"gorm.io/gorm"

	"keel/server/internal/modules/system/options"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
)

// GormRepository is the GORM-backed Repository.
type GormRepository struct {
	db *gorm.DB
}

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) Options(ctx context.Context, tenantID int64, query options.Query) ([]options.View, error) {
	return options.List(r.db.WithContext(ctx).Model(&model.Position{}), tenantID, query, []string{"code", "name"}, "sort ASC, id ASC")
}

func (r *GormRepository) List(ctx context.Context, filter Filter) (Page, error) {
	query := r.db.WithContext(ctx).Model(&model.Position{}).Where("tenant_id = ?", filter.TenantID)
	if filter.Keyword != "" {
		like := "%" + filter.Keyword + "%"
		query = query.Where("(code ILIKE ? OR name ILIKE ?)", like, like)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return Page{}, err
	}
	var rows []model.Position
	if err := query.Order("sort ASC, id ASC").Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).Find(&rows).Error; err != nil {
		return Page{}, err
	}
	items := make([]Position, 0, len(rows))
	for _, row := range rows {
		items = append(items, toPosition(row))
	}
	return Page{Items: items, Total: total}, nil
}

func (r *GormRepository) Create(ctx context.Context, entry *Position) error {
	row := model.Position{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		Code: entry.Code, Name: entry.Name, Sort: entry.Sort, Status: entry.Status,
	}
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return database.DBError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

// Update rewrites the mutable columns. A stale id is not an error: the legacy
// endpoint answered 200 for updates that matched no row.
func (r *GormRepository) Update(ctx context.Context, entry Position) error {
	result := r.db.WithContext(ctx).Model(&model.Position{}).
		Where("id = ? AND tenant_id = ?", entry.ID, entry.TenantID).
		Updates(map[string]any{
			"code": entry.Code, "name": entry.Name, "sort": entry.Sort,
			"status": entry.Status, "updated_by": entry.UpdatedBy,
		})
	return database.DBError(result.Error)
}

func (r *GormRepository) CountAssignments(ctx context.Context, tenantID, positionID int64) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&model.UserPosition{}).
		Where("position_id = ? AND tenant_id = ?", positionID, tenantID).Count(&count).Error
	return count, err
}

// Delete removes the row. A stale id is not an error, matching the legacy
// endpoint which always answered 200.
func (r *GormRepository) Delete(ctx context.Context, tenantID, id int64) error {
	return database.DBError(r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&model.Position{}).Error)
}

func toPosition(row model.Position) Position {
	return Position{
		ID: row.ID, TenantID: row.TenantID, Code: row.Code, Name: row.Name, Sort: row.Sort, Status: row.Status,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}
