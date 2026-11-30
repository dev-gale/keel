package dictionary

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
)

// GormTypeRepository is the GORM-backed TypeRepository.
type GormTypeRepository struct {
	db *gorm.DB
}

func NewGormTypeRepository(db *gorm.DB) *GormTypeRepository {
	return &GormTypeRepository{db: db}
}

func (r *GormTypeRepository) List(ctx context.Context, filter TypeFilter) (TypePage, error) {
	query := r.db.WithContext(ctx).Model(&model.DictType{}).Where("tenant_id = ?", filter.TenantID)
	if filter.Keyword != "" {
		like := "%" + filter.Keyword + "%"
		query = query.Where("(code ILIKE ? OR name ILIKE ?)", like, like)
	}
	if filter.Code != "" {
		query = query.Where("code = ?", filter.Code)
	}
	if filter.Name != "" {
		query = query.Where("name ILIKE ?", "%"+filter.Name+"%")
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return TypePage{}, err
	}
	var rows []model.DictType
	if err := query.Order("id DESC").Offset((filter.Page - 1) * filter.PageSize).Limit(filter.PageSize).Find(&rows).Error; err != nil {
		return TypePage{}, err
	}
	items := make([]Type, 0, len(rows))
	for _, row := range rows {
		items = append(items, toType(row))
	}
	return TypePage{Items: items, Total: total}, nil
}

func (r *GormTypeRepository) GetForUpdate(ctx context.Context, tenantID, id int64) (Type, error) {
	var row model.DictType
	if err := dictionaryDB(ctx, r.db).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = ? AND tenant_id = ?", id, tenantID).First(&row).Error; err != nil {
		return Type{}, dictionaryError(err)
	}
	return toType(row), nil
}

func (r *GormTypeRepository) Create(ctx context.Context, entry *Type) error {
	row := model.DictType{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		Code: entry.Code, Name: entry.Name, Status: entry.Status,
	}
	if err := dictionaryDB(ctx, r.db).Create(&row).Error; err != nil {
		return dictionaryError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *GormTypeRepository) Update(ctx context.Context, entry Type) error {
	result := dictionaryDB(ctx, r.db).Model(&model.DictType{}).
		Where("id = ? AND tenant_id = ?", entry.ID, entry.TenantID).
		Updates(map[string]any{
			"code": entry.Code, "name": entry.Name, "status": entry.Status, "updated_by": entry.UpdatedBy,
		})
	if result.Error != nil {
		return dictionaryError(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("dictionary resource not found")
	}
	return nil
}

func (r *GormTypeRepository) Delete(ctx context.Context, tenantID, id int64) error {
	result := dictionaryDB(ctx, r.db).Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&model.DictType{})
	if result.Error != nil {
		return dictionaryError(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("dictionary resource not found")
	}
	return nil
}

func (r *GormTypeRepository) CountItems(ctx context.Context, tenantID, typeID int64) (int64, error) {
	var count int64
	err := dictionaryDB(ctx, r.db).Model(&model.DictItem{}).
		Where("dict_type_id = ? AND tenant_id = ?", typeID, tenantID).Count(&count).Error
	return count, err
}

// GormItemRepository is the GORM-backed ItemRepository.
type GormItemRepository struct {
	db *gorm.DB
}

func NewGormItemRepository(db *gorm.DB) *GormItemRepository {
	return &GormItemRepository{db: db}
}

func (r *GormItemRepository) List(ctx context.Context, filter ItemFilter) (ItemPage, error) {
	query := r.db.WithContext(ctx).Model(&model.DictItem{}).Where("tenant_id = ?", filter.TenantID)
	if filter.DictTypeID > 0 {
		query = query.Where("dict_type_id = ?", filter.DictTypeID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return ItemPage{}, err
	}
	var rows []model.DictItem
	if err := query.Order("sort ASC, id ASC").Offset((filter.Page - 1) * filter.PageSize).Limit(filter.PageSize).Find(&rows).Error; err != nil {
		return ItemPage{}, err
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, toItem(row))
	}
	return ItemPage{Items: items, Total: total}, nil
}

func (r *GormItemRepository) Create(ctx context.Context, entry *Item) error {
	row := model.DictItem{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		DictTypeID: entry.DictTypeID, Label: entry.Label, Value: entry.Value,
		Color: entry.Color, Sort: entry.Sort, Status: entry.Status,
	}
	if err := dictionaryDB(ctx, r.db).Create(&row).Error; err != nil {
		return dictionaryError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *GormItemRepository) Update(ctx context.Context, entry Item) error {
	result := dictionaryDB(ctx, r.db).Model(&model.DictItem{}).
		Where("id = ? AND tenant_id = ?", entry.ID, entry.TenantID).
		Updates(map[string]any{
			"dict_type_id": entry.DictTypeID, "label": entry.Label, "value": entry.Value,
			"color": entry.Color, "sort": entry.Sort, "status": entry.Status, "updated_by": entry.UpdatedBy,
		})
	if result.Error != nil {
		return dictionaryError(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("dictionary resource not found")
	}
	return nil
}

func (r *GormItemRepository) Delete(ctx context.Context, tenantID, id int64) error {
	result := dictionaryDB(ctx, r.db).Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&model.DictItem{})
	if result.Error != nil {
		return dictionaryError(result.Error)
	}
	if result.RowsAffected == 0 {
		return apperror.NotFound("dictionary resource not found")
	}
	return nil
}

func (r *GormItemRepository) ListEnabledByCode(ctx context.Context, tenantID int64, code string) ([]Item, error) {
	var rows []model.DictItem
	// A left join distinguishes a missing type from an enabled type with no items in one snapshot.
	if err := dictionaryDB(ctx, r.db).Table("sys_dict_types AS t").Select("i.*").
		Joins(`LEFT JOIN sys_dict_items AS i ON i.tenant_id = t.tenant_id AND i.dict_type_id = t.id
			AND i.status = 'enabled' AND i.deleted_at IS NULL`).
		Where("t.tenant_id = ? AND t.code = ? AND t.status = 'enabled' AND t.deleted_at IS NULL", tenantID, code).
		Order("i.sort, i.id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, dictionaryError(gorm.ErrRecordNotFound)
	}
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		if row.ID != 0 {
			items = append(items, toItem(row))
		}
	}
	return items, nil
}

func dictionaryDB(ctx context.Context, db *gorm.DB) *gorm.DB {
	if tx, ok := uow.Tx(ctx); ok {
		db = tx
	}
	return db.WithContext(ctx)
}

func toType(row model.DictType) Type {
	return Type{
		ID: row.ID, TenantID: row.TenantID, Code: row.Code, Name: row.Name, Status: row.Status,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func toItem(row model.DictItem) Item {
	return Item{
		ID: row.ID, TenantID: row.TenantID, DictTypeID: row.DictTypeID, Label: row.Label,
		Value: row.Value, Color: row.Color, Sort: row.Sort, Status: row.Status,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func dictionaryError(err error) error {
	mapped := database.DBError(err)
	if mapped == err {
		return err
	}
	return mapped
}
