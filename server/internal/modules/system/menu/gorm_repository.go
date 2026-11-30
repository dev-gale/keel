package menu

import (
	"context"

	"gorm.io/gorm"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/uow"
)

// GormRepository is the GORM-backed Repository.
type GormRepository struct {
	db *gorm.DB
}

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) List(ctx context.Context, tenantID int64) ([]Menu, error) {
	var rows []model.Menu
	if err := r.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Order("sort ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	menus := toMenus(rows)
	ids := make([]int64, 0, len(menus))
	for _, node := range menus {
		ids = append(ids, node.ID)
	}
	for menuID, apiIDs := range r.listAPIIDsByMenus(ctx, ids) {
		for i := range menus {
			if menus[i].ID == menuID {
				menus[i].APIIDs = apiIDs
			}
		}
	}
	return menus, nil
}

func (r *GormRepository) Get(ctx context.Context, tenantID, id int64) (Menu, error) {
	var row model.Menu
	if err := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).First(&row).Error; err != nil {
		return Menu{}, menuError(err)
	}
	node := toMenu(row)
	node.APIIDs = r.listAPIIDs(ctx, tenantID, id)
	return node, nil
}

func (r *GormRepository) Find(ctx context.Context, tenantID, id int64) (Menu, error) {
	var row model.Menu
	if err := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).First(&row).Error; err != nil {
		return Menu{}, menuError(err)
	}
	return toMenu(row), nil
}

func (r *GormRepository) listAPIIDs(ctx context.Context, tenantID, id int64) []int64 {
	var apiIDs []int64
	// The legacy getter ignored the relation lookup error and returned the node
	// with an empty api_ids list, so the failure is swallowed here too.
	_ = r.db.WithContext(ctx).Model(&model.MenuAPI{}).
		Where("menu_id = ? AND tenant_id = ?", id, tenantID).Order("api_id").Pluck("api_id", &apiIDs).Error
	return apiIDs
}

func (r *GormRepository) listAPIIDsByMenus(ctx context.Context, menuIDs []int64) map[int64][]int64 {
	links := make(map[int64][]int64)
	if len(menuIDs) == 0 {
		return links
	}
	var rows []model.MenuAPI
	// The legacy listing ignored relation lookup failures and returned the
	// nodes with empty api_ids, so a failure here is not fatal either.
	if err := r.db.WithContext(ctx).Where("menu_id IN ?", menuIDs).Find(&rows).Error; err != nil {
		return links
	}
	for _, row := range rows {
		links[row.MenuID] = append(links[row.MenuID], row.APIID)
	}
	return links
}

func (r *GormRepository) Create(ctx context.Context, entry *Menu) error {
	row := model.Menu{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		ParentID: entry.ParentID, Type: entry.Type, Code: entry.Code, Name: entry.Name,
		Path: entry.Path, Component: entry.Component, PermCode: entry.PermCode, Icon: entry.Icon,
		Sort: entry.Sort, Visible: entry.Visible, Status: entry.Status,
	}
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return menuError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *GormRepository) Update(ctx context.Context, entry Menu) error {
	if err := r.db.WithContext(ctx).Model(&model.Menu{}).Where("id = ? AND tenant_id = ?", entry.ID, entry.TenantID).
		Updates(map[string]any{
			"parent_id": entry.ParentID, "type": entry.Type, "code": entry.Code, "name": entry.Name,
			"path": entry.Path, "component": entry.Component, "perm_code": entry.PermCode, "icon": entry.Icon,
			"sort": entry.Sort, "visible": entry.Visible, "status": entry.Status, "updated_by": entry.UpdatedBy,
		}).Error; err != nil {
		return menuError(err)
	}
	return nil
}

func (r *GormRepository) CountChildren(ctx context.Context, tenantID, id int64) (int64, error) {
	var count int64
	if err := r.db.WithContext(ctx).Model(&model.Menu{}).
		Where("parent_id = ? AND tenant_id = ?", id, tenantID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (r *GormRepository) ValidateAPIs(ctx context.Context, tenantID int64, apiIDs []int64) error {
	return database.ValidateIDs(r.db.WithContext(ctx), "sys_apis", tenantID, apiIDs)
}

func (r *GormRepository) ReplaceAPILinks(ctx context.Context, tenantID, id int64, apiIDs []int64) error {
	if err := r.db.WithContext(ctx).Where("tenant_id = ? AND menu_id = ?", tenantID, id).Delete(&model.MenuAPI{}).Error; err != nil {
		return menuError(err)
	}
	for _, apiID := range uniqueIDs(apiIDs) {
		link := model.MenuAPI{TenantID: tenantID, MenuID: id, APIID: apiID}
		if err := r.db.WithContext(ctx).Create(&link).Error; err != nil {
			return menuError(err)
		}
	}
	return nil
}

func (r *GormRepository) DeleteAPILinks(ctx context.Context, tenantID, id int64) error {
	if err := r.db.WithContext(ctx).Where("menu_id = ? AND tenant_id = ?", id, tenantID).Delete(&model.MenuAPI{}).Error; err != nil {
		return menuError(err)
	}
	return nil
}

func (r *GormRepository) DeleteRoleLinks(ctx context.Context, tenantID, id int64) error {
	if err := r.db.WithContext(ctx).Where("menu_id = ? AND tenant_id = ?", id, tenantID).Delete(&model.RoleMenu{}).Error; err != nil {
		return menuError(err)
	}
	return nil
}

func (r *GormRepository) Delete(ctx context.Context, tenantID, id int64) error {
	if err := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&model.Menu{}).Error; err != nil {
		return menuError(err)
	}
	return nil
}

// WithinTx runs work against a repository bound to one database transaction.
func (r *GormRepository) WithinTx(ctx context.Context, work func(ctx context.Context, tx Repository) error) error {
	err := uow.New(r.db).Do(ctx, func(txCtx context.Context) error {
		tx, ok := uow.Tx(txCtx)
		if !ok {
			return uow.ErrNoTransaction
		}
		return work(txCtx, &GormRepository{db: tx})
	})
	return menuError(err)
}

func toMenu(row model.Menu) Menu {
	return Menu{
		ID: row.ID, TenantID: row.TenantID, ParentID: row.ParentID, Type: row.Type, Code: row.Code,
		Name: row.Name, Path: row.Path, Component: row.Component, PermCode: row.PermCode, Icon: row.Icon,
		Sort: row.Sort, Visible: row.Visible, Status: row.Status,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

// toMenus keeps a nil slice for an empty result so the flat listing still
// serialises as null, matching the legacy handler.
func toMenus(rows []model.Menu) []Menu {
	if len(rows) == 0 {
		return nil
	}
	menus := make([]Menu, 0, len(rows))
	for _, row := range rows {
		menus = append(menus, toMenu(row))
	}
	return menus
}

func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func menuError(err error) error {
	if err == nil {
		return nil
	}
	mapped := database.DBError(err)
	if mapped == err {
		return err
	}
	return mapped
}
