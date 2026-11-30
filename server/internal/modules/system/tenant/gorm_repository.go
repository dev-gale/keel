package tenant

import (
	"context"
	"strings"

	"gorm.io/gorm"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
)

// platformTenantID is the platform tenant that owns the template rows.
const platformTenantID int64 = 1

// GormRepository is the GORM-backed tenant Repository. Every method runs on the
// caller's control connection so platform rows bypass tenant RLS.
type GormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func (r *GormRepository) ListPackages(ctx context.Context, tenantID int64) ([]Package, error) {
	var rows []model.TenantPackage
	if err := r.db.WithContext(ctx).Where("tenant_id = ?", tenantID).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]Package, 0, len(rows))
	for _, row := range rows {
		items = append(items, toPackage(row))
	}
	return items, nil
}

func (r *GormRepository) CreatePackage(ctx context.Context, entry *Package) error {
	row := model.TenantPackage{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		Name: entry.Name, Code: entry.Code, LimitsJSON: entry.LimitsJSON, Status: entry.Status,
	}
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return database.DBError(err)
	}
	entry.ID = row.ID
	return nil
}

func (r *GormRepository) UpdatePackage(ctx context.Context, entry Package) error {
	result := r.db.WithContext(ctx).Model(&model.TenantPackage{}).
		Where("id = ? AND tenant_id = ?", entry.ID, entry.TenantID).
		Updates(map[string]any{
			"name": entry.Name, "code": entry.Code, "limits_json": entry.LimitsJSON,
			"status": entry.Status, "updated_by": entry.UpdatedBy,
		})
	if result.Error != nil {
		return database.DBError(result.Error)
	}
	return nil
}

func (r *GormRepository) ListTenants(ctx context.Context) ([]Tenant, error) {
	var rows []model.Tenant
	if err := r.db.WithContext(ctx).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]Tenant, 0, len(rows))
	for _, row := range rows {
		items = append(items, toTenant(row))
	}
	return items, nil
}

func (r *GormRepository) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return uow.Do(r.db, database.WithControl(ctx), fn)
}

func (r *GormRepository) UpdateTenant(ctx context.Context, entry Tenant) error {
	db := r.db
	if tx, ok := uow.Tx(ctx); ok {
		db = tx
	}
	result := db.WithContext(ctx).Model(&model.Tenant{}).Where("id = ?", entry.ID).Updates(map[string]any{
		"name": entry.Name, "package_id": entry.PackageID, "status": entry.Status,
		"expires_at": entry.ExpiresAt, "updated_by": entry.UpdatedBy,
	})
	if result.Error != nil {
		return database.DBError(result.Error)
	}
	return nil
}

// Provision clones the platform template rows into the new tenant atomically.
func (r *GormRepository) Provision(ctx context.Context, spec ProvisionSpec) (CreateResult, error) {
	var tenant model.Tenant
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var pkg model.TenantPackage
		if err := tx.Where("id = ? AND status = 'enabled'", spec.PackageID).First(&pkg).Error; err != nil {
			return apperror.Invalid("tenant package not found")
		}
		packageID := spec.PackageID
		tenant = model.Tenant{
			Name: spec.Name, Code: spec.Code, PackageID: &packageID, Status: "enabled",
			ExpiresAt: spec.ExpiresAt, CreatedBy: spec.ActorID, UpdatedBy: spec.ActorID,
		}
		tenant.TenantID = platformTenantID
		if err := tx.Create(&tenant).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Tenant{}).Where("id = ?", tenant.ID).Update("tenant_id", tenant.ID).Error; err != nil {
			return err
		}
		return cloneTemplate(tx, tenant.ID, spec, &tenant)
	})
	if err != nil {
		return CreateResult{}, database.DBError(err)
	}
	return CreateResult{ID: tenant.ID, Code: tenant.Code, AdminUsername: spec.AdminUsername}, nil
}

func cloneTemplate(tx *gorm.DB, targetTenant int64, spec ProvisionSpec, tenant *model.Tenant) error {
	role := model.Role{TenantID: targetTenant, Code: "tenant_admin", Name: "租户管理员", DataScope: "all", Status: "enabled"}
	if err := tx.Create(&role).Error; err != nil {
		return err
	}
	org := model.Org{TenantID: targetTenant, Name: spec.OrgName, Code: "headquarters", Sort: 1, Status: "enabled"}
	if err := tx.Create(&org).Error; err != nil {
		return err
	}
	position := model.Position{TenantID: targetTenant, Code: "tenant_admin", Name: "租户管理员", Sort: 1, Status: "enabled"}
	if err := tx.Create(&position).Error; err != nil {
		return err
	}
	apiIDMap, err := cloneAPIs(tx, targetTenant)
	if err != nil {
		return err
	}
	menuIDMap, menuIDs, err := cloneMenus(tx, targetTenant)
	if err != nil {
		return err
	}
	if err := cloneMenuAPIs(tx, targetTenant, menuIDMap, apiIDMap); err != nil {
		return err
	}
	for _, menuID := range menuIDs {
		if err := tx.Create(&model.RoleMenu{TenantID: targetTenant, RoleID: role.ID, MenuID: menuID}).Error; err != nil {
			return err
		}
	}
	nickname := spec.AdminNickname
	if nickname == "" {
		nickname = "租户管理员"
	}
	user := model.User{
		TenantID: targetTenant, OrgID: &org.ID, Username: spec.AdminUsername,
		PasswordHash: spec.PasswordHash, Nickname: nickname, Status: "enabled",
	}
	if err := tx.Create(&user).Error; err != nil {
		return err
	}
	if err := tx.Create(&model.UserRole{TenantID: targetTenant, UserID: user.ID, RoleID: role.ID}).Error; err != nil {
		return err
	}
	if err := tx.Create(&model.UserPosition{TenantID: targetTenant, UserID: user.ID, PositionID: position.ID}).Error; err != nil {
		return err
	}
	_ = tenant
	return nil
}

func cloneAPIs(tx *gorm.DB, targetTenant int64) (map[int64]int64, error) {
	var sources []model.API
	if err := tx.Where("tenant_id = ?", platformTenantID).Find(&sources).Error; err != nil {
		return nil, err
	}
	mapping := make(map[int64]int64, len(sources))
	for _, source := range sources {
		clone := model.API{
			TenantID: targetTenant, Method: source.Method, Path: source.Path, Name: source.Name,
			GroupName: source.GroupName, Status: source.Status,
		}
		if err := tx.Create(&clone).Error; err != nil {
			return nil, err
		}
		mapping[source.ID] = clone.ID
	}
	return mapping, nil
}

func cloneMenus(tx *gorm.DB, targetTenant int64) (map[int64]int64, []int64, error) {
	var sources []model.Menu
	if err := tx.Where("tenant_id = ? AND deleted_at IS NULL", platformTenantID).Order("id ASC").Find(&sources).Error; err != nil {
		return nil, nil, err
	}
	mapping := make(map[int64]int64, len(sources))
	cloned := make([]int64, 0, len(sources))
	for _, source := range sources {
		if strings.HasPrefix(source.Code, "system_tenant") {
			continue
		}
		var parentID *int64
		if source.ParentID != nil {
			if mapped, ok := mapping[*source.ParentID]; ok {
				parentID = &mapped
			}
		}
		clone := model.Menu{
			TenantID: targetTenant, ParentID: parentID, Type: source.Type, Code: source.Code,
			Name: source.Name, Path: source.Path, Component: source.Component, PermCode: source.PermCode,
			Icon: source.Icon, Sort: source.Sort, Visible: source.Visible, Status: source.Status,
		}
		if err := tx.Create(&clone).Error; err != nil {
			return nil, nil, err
		}
		mapping[source.ID] = clone.ID
		cloned = append(cloned, clone.ID)
	}
	return mapping, cloned, nil
}

func cloneMenuAPIs(tx *gorm.DB, targetTenant int64, menuIDMap, apiIDMap map[int64]int64) error {
	var links []model.MenuAPI
	if err := tx.Where("tenant_id = ?", platformTenantID).Find(&links).Error; err != nil {
		return err
	}
	for _, link := range links {
		menuID, menuOK := menuIDMap[link.MenuID]
		apiID, apiOK := apiIDMap[link.APIID]
		if !menuOK || !apiOK {
			continue
		}
		if err := tx.Create(&model.MenuAPI{TenantID: targetTenant, MenuID: menuID, APIID: apiID}).Error; err != nil {
			return err
		}
	}
	return nil
}

func toPackage(row model.TenantPackage) Package {
	return Package{
		ID: row.ID, TenantID: row.TenantID, Name: row.Name, Code: row.Code,
		LimitsJSON: row.LimitsJSON, Status: row.Status,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func toTenant(row model.Tenant) Tenant {
	return Tenant{
		ID: row.ID, TenantID: row.TenantID, Name: row.Name, Code: row.Code, PackageID: row.PackageID,
		Status: row.Status, ExpiresAt: row.ExpiresAt,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}
