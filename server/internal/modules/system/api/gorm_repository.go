package api

import (
	"context"

	"gorm.io/gorm"

	"keel/server/internal/modules/system/options"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
)

// GormRepository is the GORM-backed Repository.
type GormRepository struct {
	db *gorm.DB
}

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) Options(ctx context.Context, tenantID int64, query options.Query) ([]options.View, error) {
	return options.List(r.db.WithContext(ctx).Model(&model.API{}), tenantID, query, []string{"path", "name", "group_name"}, "group_name ASC, path ASC, id ASC")
}

func (r *GormRepository) List(ctx context.Context, filter Filter) (Page, error) {
	query := r.db.WithContext(ctx).Model(&model.API{}).Where("tenant_id = ?", filter.TenantID)
	if filter.Keyword != "" {
		like := "%" + filter.Keyword + "%"
		query = query.Where("(path ILIKE ? OR name ILIKE ? OR group_name ILIKE ?)", like, like, like)
	}
	if filter.Method != "" {
		query = query.Where("method = ?", filter.Method)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return Page{}, err
	}
	var rows []model.API
	if err := query.Order("group_name ASC, path ASC").Offset((filter.Page - 1) * filter.PageSize).Limit(filter.PageSize).Find(&rows).Error; err != nil {
		return Page{}, err
	}
	// Kept as a nil slice when empty so an empty listing still serialises as
	// null, exactly as the legacy endpoint did.
	var items []API
	for _, row := range rows {
		items = append(items, toAPI(row))
	}
	return Page{Items: items, Total: total}, nil
}

func (r *GormRepository) Create(ctx context.Context, entry *API) error {
	row := model.API{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		Method: entry.Method, Path: entry.Path, Name: entry.Name, GroupName: entry.GroupName, Status: entry.Status,
	}
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return apiError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

// Update writes the mutable columns of an existing endpoint.
func (r *GormRepository) Update(ctx context.Context, entry API) error {
	result := r.db.WithContext(ctx).Model(&model.API{}).
		Where("id = ? AND tenant_id = ?", entry.ID, entry.TenantID).
		Updates(map[string]any{
			"method": entry.Method, "path": entry.Path, "name": entry.Name,
			"group_name": entry.GroupName, "status": entry.Status, "updated_by": entry.UpdatedBy,
		})
	if result.Error != nil {
		return apiError(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("API not found")
	}
	return nil
}

func (r *GormRepository) DeleteLinks(ctx context.Context, tenantID, apiID int64) error {
	if err := r.db.WithContext(ctx).Where("api_id = ? AND tenant_id = ?", apiID, tenantID).Delete(&model.MenuAPI{}).Error; err != nil {
		return apiError(err)
	}
	return nil
}

func (r *GormRepository) Delete(ctx context.Context, tenantID, id int64) error {
	if err := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&model.API{}).Error; err != nil {
		return apiError(err)
	}
	return nil
}

// WithinTx runs work against a repository bound to one database transaction.
func (r *GormRepository) WithinTx(ctx context.Context, work func(tx Repository) error) error {
	err := uow.New(r.db).Do(ctx, func(txCtx context.Context) error {
		tx, ok := uow.Tx(txCtx)
		if !ok {
			return uow.ErrNoTransaction
		}
		return work(&GormRepository{db: tx})
	})
	return apiError(err)
}

func toAPI(row model.API) API {
	return API{
		ID: row.ID, TenantID: row.TenantID, Method: row.Method, Path: row.Path, Name: row.Name,
		GroupName: row.GroupName, Status: row.Status, CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func apiError(err error) error {
	mapped := database.DBError(err)
	if mapped == err {
		return err
	}
	return mapped
}
