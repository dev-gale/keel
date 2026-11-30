package org

import (
	"context"

	"gorm.io/gorm"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/uow"
)

// GormRepository is the GORM-backed OrgRepository and Transactor.
type GormRepository struct {
	db *gorm.DB
}

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) conn(ctx context.Context) *gorm.DB {
	if tx, ok := uow.Tx(ctx); ok {
		return tx.WithContext(ctx)
	}
	return r.db.WithContext(ctx)
}

// WithinTx implements Transactor.
func (r *GormRepository) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return uow.New(r.db).Do(ctx, fn)
}

func (r *GormRepository) List(ctx context.Context, tenantID int64, scope datascope.Scope) ([]Org, error) {
	query := r.conn(ctx).Where("tenant_id = ?", tenantID)
	if condition, args := scope.OrgCondition("sys_orgs"); condition != "" {
		query = query.Where(condition, args...)
	}
	var rows []model.Org
	if err := query.Order("sort ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return toOrgs(rows), nil
}

func (r *GormRepository) GetScoped(ctx context.Context, tenantID, id int64, scope datascope.Scope) (Org, error) {
	var row model.Org
	query := r.conn(ctx).Where("id = ? AND tenant_id = ?", id, tenantID)
	if condition, args := scope.OrgCondition("sys_orgs"); condition != "" {
		query = query.Where(condition, args...)
	}
	if err := query.First(&row).Error; err != nil {
		return Org{}, database.DBError(err)
	}
	return toOrg(row), nil
}

func (r *GormRepository) Get(ctx context.Context, tenantID, id int64) (Org, error) {
	var row model.Org
	if err := r.conn(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).First(&row).Error; err != nil {
		return Org{}, database.DBError(err)
	}
	return toOrg(row), nil
}

func (r *GormRepository) Create(ctx context.Context, entry *Org) error {
	row := model.Org{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		ParentID: entry.ParentID, Name: entry.Name, Code: entry.Code, Sort: entry.Sort, Status: entry.Status,
	}
	if err := r.conn(ctx).Create(&row).Error; err != nil {
		return database.DBError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *GormRepository) Update(ctx context.Context, entry Org) error {
	result := r.conn(ctx).Model(&model.Org{}).Where("id = ? AND tenant_id = ?", entry.ID, entry.TenantID).
		Updates(map[string]any{
			"parent_id": entry.ParentID, "name": entry.Name, "code": entry.Code,
			"sort": entry.Sort, "status": entry.Status, "updated_by": entry.UpdatedBy,
		})
	return database.DBError(result.Error)
}

func (r *GormRepository) CountChildren(ctx context.Context, tenantID, id int64) (int64, error) {
	var count int64
	err := r.conn(ctx).Model(&model.Org{}).
		Where("parent_id = ? AND tenant_id = ?", id, tenantID).Count(&count).Error
	return count, err
}

func (r *GormRepository) CountUsers(ctx context.Context, tenantID, orgID int64) (int64, error) {
	var count int64
	err := r.conn(ctx).Model(&model.User{}).
		Where("org_id = ? AND tenant_id = ?", orgID, tenantID).Count(&count).Error
	return count, err
}

func (r *GormRepository) Delete(ctx context.Context, tenantID, id int64) error {
	return database.DBError(r.conn(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&model.Org{}).Error)
}

func toOrg(row model.Org) Org {
	return Org{
		ID: row.ID, TenantID: row.TenantID, ParentID: row.ParentID, Name: row.Name, Code: row.Code,
		Sort: row.Sort, Status: row.Status,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func toOrgs(rows []model.Org) []Org {
	entries := make([]Org, 0, len(rows))
	for _, row := range rows {
		entries = append(entries, toOrg(row))
	}
	return entries
}
