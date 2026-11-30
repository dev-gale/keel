package role

import (
	"context"

	"gorm.io/gorm"

	"keel/server/internal/modules/system/options"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/uow"
)

// GormRepository is the GORM-backed Repository and Transactor.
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

func (r *GormRepository) Options(ctx context.Context, tenantID int64, query options.Query) ([]options.View, error) {
	return options.List(r.conn(ctx).Model(&model.Role{}), tenantID, query, []string{"code", "name"}, "id ASC")
}

func (r *GormRepository) List(ctx context.Context, filter RoleFilter) (RolePage, error) {
	query := r.conn(ctx).Model(&model.Role{}).Where("tenant_id = ?", filter.TenantID)
	if filter.Keyword != "" {
		like := "%" + filter.Keyword + "%"
		query = query.Where("(code ILIKE ? OR name ILIKE ?)", like, like)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return RolePage{}, err
	}
	var rows []model.Role
	if err := query.Order("id ASC").Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).Find(&rows).Error; err != nil {
		return RolePage{}, err
	}
	counts := make(map[int64]int64, len(rows))
	if len(rows) != 0 {
		ids := make([]int64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		var members []struct {
			RoleID int64
			Count  int64
		}
		if err := r.conn(ctx).Model(&model.UserRole{}).Select("role_id, count(*) AS count").
			Where("tenant_id = ? AND role_id IN ?", filter.TenantID, ids).
			Group("role_id").Scan(&members).Error; err != nil {
			return RolePage{}, err
		}
		for _, member := range members {
			counts[member.RoleID] = member.Count
		}
	}
	items := make([]Role, 0, len(rows))
	for _, row := range rows {
		entry := toRole(row)
		entry.UserCount = counts[row.ID]
		items = append(items, entry)
	}
	return RolePage{Items: items, Total: total}, nil
}

func (r *GormRepository) Get(ctx context.Context, tenantID, id int64) (RoleDetail, error) {
	var row model.Role
	if err := r.conn(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).First(&row).Error; err != nil {
		return RoleDetail{}, database.DBError(err)
	}
	var menuIDs []int64
	if err := r.conn(ctx).Model(&model.RoleMenu{}).
		Where("role_id = ? AND tenant_id = ?", id, tenantID).
		Order("menu_id").Pluck("menu_id", &menuIDs).Error; err != nil {
		return RoleDetail{}, err
	}
	var orgIDs []int64
	if err := r.conn(ctx).Model(&model.RoleOrg{}).
		Where("role_id = ? AND tenant_id = ?", id, tenantID).
		Order("org_id").Pluck("org_id", &orgIDs).Error; err != nil {
		return RoleDetail{}, err
	}
	var userCount int64
	r.conn(ctx).Model(&model.UserRole{}).
		Where("role_id = ? AND tenant_id = ?", id, tenantID).Count(&userCount)
	detail := RoleDetail{MenuIDs: menuIDs, OrgIDs: orgIDs}
	detail.Role = toRole(row)
	detail.UserCount = userCount
	return detail, nil
}

func (r *GormRepository) Create(ctx context.Context, entry *Role) error {
	row := model.Role{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		Code: entry.Code, Name: entry.Name, DataScope: entry.DataScope, Status: entry.Status,
	}
	if err := r.conn(ctx).Create(&row).Error; err != nil {
		return database.DBError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *GormRepository) Update(ctx context.Context, tenantID, id int64, changes RoleChanges) error {
	result := r.conn(ctx).Model(&model.Role{}).Where("id = ? AND tenant_id = ?", id, tenantID).
		Updates(map[string]any{
			"code": changes.Code, "name": changes.Name, "status": changes.Status,
			"data_scope": changes.DataScope, "updated_by": changes.UpdatedBy,
		})
	if result.Error != nil {
		return database.DBError(result.Error)
	}
	return nil
}

func (r *GormRepository) SetStatus(ctx context.Context, tenantID, id int64, status string, actorID int64) error {
	result := r.conn(ctx).Model(&model.Role{}).Where("id = ? AND tenant_id = ?", id, tenantID).
		Updates(map[string]any{"status": status, "updated_by": actorID})
	if result.Error != nil {
		return database.DBError(result.Error)
	}
	if result.RowsAffected == 0 {
		return database.DBError(gorm.ErrRecordNotFound)
	}
	return nil
}

func (r *GormRepository) Delete(ctx context.Context, tenantID, id int64) error {
	if err := r.conn(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&model.Role{}).Error; err != nil {
		return database.DBError(err)
	}
	return nil
}

func (r *GormRepository) DeleteMenus(ctx context.Context, tenantID, roleID int64) error {
	if err := r.conn(ctx).Where("role_id = ? AND tenant_id = ?", roleID, tenantID).
		Delete(&model.RoleMenu{}).Error; err != nil {
		return database.DBError(err)
	}
	return nil
}

func (r *GormRepository) ReplaceMenus(ctx context.Context, tenantID, roleID int64, menuIDs []int64) error {
	if err := r.conn(ctx).Where("tenant_id = ? AND role_id = ?", tenantID, roleID).
		Delete(&model.RoleMenu{}).Error; err != nil {
		return database.DBError(err)
	}
	for _, menuID := range uniqueIDs(menuIDs) {
		link := model.RoleMenu{TenantID: tenantID, RoleID: roleID, MenuID: menuID}
		if err := r.conn(ctx).Create(&link).Error; err != nil {
			return database.DBError(err)
		}
	}
	return nil
}

func (r *GormRepository) ReplaceOrgs(ctx context.Context, tenantID, roleID int64, orgIDs []int64) error {
	if err := r.conn(ctx).Where("tenant_id = ? AND role_id = ?", tenantID, roleID).
		Delete(&model.RoleOrg{}).Error; err != nil {
		return database.DBError(err)
	}
	for _, orgID := range uniqueIDs(orgIDs) {
		link := model.RoleOrg{TenantID: tenantID, RoleID: roleID, OrgID: orgID}
		if err := r.conn(ctx).Create(&link).Error; err != nil {
			return database.DBError(err)
		}
	}
	return nil
}

func (r *GormRepository) UserIDs(ctx context.Context, tenantID, roleID int64) ([]int64, error) {
	var userIDs []int64
	err := r.conn(ctx).Model(&model.UserRole{}).
		Where("role_id = ? AND tenant_id = ?", roleID, tenantID).
		Pluck("user_id", &userIDs).Error
	return userIDs, err
}

func (r *GormRepository) CountUsers(ctx context.Context, tenantID, roleID int64) (int64, error) {
	var count int64
	err := r.conn(ctx).Model(&model.UserRole{}).
		Where("role_id = ? AND tenant_id = ?", roleID, tenantID).Count(&count).Error
	return count, err
}

func (r *GormRepository) MenuParents(ctx context.Context, tenantID int64) (map[int64]*int64, error) {
	var rows []model.Menu
	if err := r.conn(ctx).Select("id", "parent_id").Where("tenant_id = ?", tenantID).Find(&rows).Error; err != nil {
		return nil, err
	}
	parents := make(map[int64]*int64, len(rows))
	for _, row := range rows {
		parents[row.ID] = row.ParentID
	}
	return parents, nil
}

func (r *GormRepository) ValidateOrgs(ctx context.Context, tenantID int64, ids []int64) error {
	return database.ValidateIDs(r.conn(ctx), "sys_orgs", tenantID, ids)
}

func toRole(row model.Role) Role {
	return Role{
		ID: row.ID, TenantID: row.TenantID, Code: row.Code, Name: row.Name, DataScope: row.DataScope,
		Status: row.Status, CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}
