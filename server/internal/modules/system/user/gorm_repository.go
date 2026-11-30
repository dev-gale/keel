package user

import (
	"context"
	"time"

	"gorm.io/gorm"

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

func (r *GormRepository) scoped(ctx context.Context, query *gorm.DB, scope ScopeFilter) *gorm.DB {
	if scope.Condition != "" {
		return query.Where(scope.Condition, scope.ConditionArg...)
	}
	return query
}

// WithinTx implements Transactor.
func (r *GormRepository) WithinTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return uow.New(r.db).Do(ctx, fn)
}

func (r *GormRepository) List(ctx context.Context, filter UserFilter) (UserPage, error) {
	query := r.conn(ctx).Model(&model.User{}).Where("tenant_id = ?", filter.TenantID)
	query = r.scoped(ctx, query, filter.Scope)
	if filter.Keyword != "" {
		like := "%" + filter.Keyword + "%"
		query = query.Where("(username ILIKE ? OR nickname ILIKE ? OR email ILIKE ? OR phone ILIKE ?)",
			like, like, like, like)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.OrgID != "" {
		query = query.Where("org_id = ?", filter.OrgID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return UserPage{}, err
	}
	var rows []model.User
	if err := query.Select("id", "tenant_id", "org_id", "username", "nickname", "email", "phone", "avatar", "status",
		"password_changed_at", "created_by", "updated_by", "created_at", "updated_at").
		Order("id DESC").Offset((filter.Page - 1) * filter.PageSize).
		Limit(filter.PageSize).Find(&rows).Error; err != nil {
		return UserPage{}, err
	}
	items := make([]User, 0, len(rows))
	for _, row := range rows {
		items = append(items, toUser(row))
	}
	return UserPage{Items: items, Total: total}, nil
}

func (r *GormRepository) GetScoped(ctx context.Context, tenantID, id int64, scope ScopeFilter) (User, error) {
	query := r.conn(ctx).Where("id = ? AND tenant_id = ?", id, tenantID)
	query = r.scoped(ctx, query, scope)
	var row model.User
	if err := query.First(&row).Error; err != nil {
		return User{}, database.DBError(err)
	}
	return toUser(row), nil
}

func (r *GormRepository) Create(ctx context.Context, entry *User) error {
	row := model.User{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		OrgID: entry.OrgID, Username: entry.Username, PasswordHash: entry.PasswordHash,
		Nickname: entry.Nickname, Email: entry.Email, Phone: entry.Phone, Avatar: entry.Avatar,
		Status: entry.Status,
	}
	if err := r.conn(ctx).Create(&row).Error; err != nil {
		return database.DBError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *GormRepository) Update(ctx context.Context, tenantID, id int64, changes UserChanges) error {
	updates := map[string]any{"updated_by": changes.UpdatedBy}
	if changes.Username != nil {
		updates["username"] = *changes.Username
	}
	if changes.Nickname != nil {
		updates["nickname"] = *changes.Nickname
	}
	if changes.Email != nil {
		updates["email"] = *changes.Email
	}
	if changes.Phone != nil {
		updates["phone"] = *changes.Phone
	}
	if changes.Avatar != nil {
		updates["avatar"] = *changes.Avatar
	}
	if changes.OrgID != nil {
		updates["org_id"] = *changes.OrgID
	}
	if changes.Status != nil {
		updates["status"] = *changes.Status
	}
	return database.DBError(r.conn(ctx).Model(&model.User{}).
		Where("id = ? AND tenant_id = ?", id, tenantID).Updates(updates).Error)
}

func (r *GormRepository) SetStatus(ctx context.Context, tenantID, id int64, status string, actorID int64) error {
	return database.DBError(r.conn(ctx).Model(&model.User{}).
		Where("id = ? AND tenant_id = ?", id, tenantID).
		Updates(map[string]any{"status": status, "updated_by": actorID}).Error)
}

func (r *GormRepository) SetPassword(ctx context.Context, tenantID, id int64, passwordHash string, changedAt time.Time, actorID int64) error {
	return database.DBError(r.conn(ctx).Model(&model.User{}).
		Where("id = ? AND tenant_id = ?", id, tenantID).
		Updates(map[string]any{
			"password_hash": passwordHash, "password_changed_at": changedAt, "updated_by": actorID,
		}).Error)
}

func (r *GormRepository) Delete(ctx context.Context, tenantID, id int64) error {
	return database.DBError(r.conn(ctx).
		Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&model.User{}).Error)
}

func (r *GormRepository) RoleIDs(ctx context.Context, tenantID, userID int64) ([]int64, error) {
	var ids []int64
	err := r.conn(ctx).Model(&model.UserRole{}).
		Where("tenant_id = ? AND user_id = ?", tenantID, userID).Pluck("role_id", &ids).Error
	return ids, err
}

func (r *GormRepository) PositionIDs(ctx context.Context, tenantID, userID int64) ([]int64, error) {
	var ids []int64
	err := r.conn(ctx).Model(&model.UserPosition{}).
		Where("tenant_id = ? AND user_id = ?", tenantID, userID).Pluck("position_id", &ids).Error
	return ids, err
}

func (r *GormRepository) ReplaceRoles(ctx context.Context, tenantID, userID int64, roleIDs []int64) error {
	if roleIDs == nil {
		return nil
	}
	if err := r.conn(ctx).Where("tenant_id = ? AND user_id = ?", tenantID, userID).
		Delete(&model.UserRole{}).Error; err != nil {
		return database.DBError(err)
	}
	for _, roleID := range uniqueIDs(roleIDs) {
		link := model.UserRole{TenantID: tenantID, UserID: userID, RoleID: roleID}
		if err := r.conn(ctx).Create(&link).Error; err != nil {
			return database.DBError(err)
		}
	}
	return nil
}

func (r *GormRepository) ReplacePositions(ctx context.Context, tenantID, userID int64, positionIDs []int64) error {
	if positionIDs == nil {
		return nil
	}
	if err := r.conn(ctx).Where("tenant_id = ? AND user_id = ?", tenantID, userID).
		Delete(&model.UserPosition{}).Error; err != nil {
		return database.DBError(err)
	}
	for _, positionID := range uniqueIDs(positionIDs) {
		link := model.UserPosition{TenantID: tenantID, UserID: userID, PositionID: positionID}
		if err := r.conn(ctx).Create(&link).Error; err != nil {
			return database.DBError(err)
		}
	}
	return nil
}

func (r *GormRepository) DeleteRelations(ctx context.Context, tenantID, userID int64) error {
	if err := r.conn(ctx).Where("tenant_id = ? AND user_id = ?", tenantID, userID).
		Delete(&model.UserRole{}).Error; err != nil {
		return database.DBError(err)
	}
	return database.DBError(r.conn(ctx).Where("tenant_id = ? AND user_id = ?", tenantID, userID).
		Delete(&model.UserPosition{}).Error)
}

func (r *GormRepository) ValidateOrgs(ctx context.Context, tenantID int64, ids []int64) error {
	return database.ValidateIDs(r.conn(ctx), "sys_orgs", tenantID, ids)
}

func (r *GormRepository) ValidateRoles(ctx context.Context, tenantID int64, ids []int64) error {
	return database.ValidateIDs(r.conn(ctx), "sys_roles", tenantID, ids)
}

func (r *GormRepository) ValidatePositions(ctx context.Context, tenantID int64, ids []int64) error {
	return database.ValidateIDs(r.conn(ctx), "sys_positions", tenantID, ids)
}

// Decorate loads the organization, role and position decoration of a batch of
// users. Query failures are deliberately swallowed: the legacy listing still
// returned the user rows with empty decoration arrays instead of failing.
func (r *GormRepository) Decorate(ctx context.Context, userIDs, orgIDs []int64) Links {
	links := Links{Orgs: map[int64]string{}}
	if len(userIDs) == 0 {
		return links
	}
	var roleLinks []RoleLink
	r.conn(ctx).Table("sys_user_roles ur").
		Select("ur.user_id, ur.role_id, r.name AS role_name").
		Joins("JOIN sys_roles r ON r.id = ur.role_id AND r.deleted_at IS NULL").
		Where("ur.user_id IN ?", userIDs).Order("r.id").Scan(&roleLinks)
	var positionLinks []PositionLink
	r.conn(ctx).Table("sys_user_positions up").
		Select("up.user_id, up.position_id, p.name AS position_name").
		Joins("JOIN sys_positions p ON p.id = up.position_id AND p.deleted_at IS NULL").
		Where("up.user_id IN ?", userIDs).Order("p.id").Scan(&positionLinks)
	if len(orgIDs) > 0 {
		var rows []model.Org
		r.conn(ctx).Where("id IN ?", orgIDs).Find(&rows)
		for _, row := range rows {
			links.Orgs[row.ID] = row.Name
		}
	}
	links.Roles = roleLinks
	links.Positions = positionLinks
	return links
}

func toUser(row model.User) User {
	return User{
		ID: row.ID, TenantID: row.TenantID, OrgID: row.OrgID, Username: row.Username,
		PasswordHash: row.PasswordHash, Nickname: row.Nickname, Email: row.Email, Phone: row.Phone,
		Avatar: row.Avatar, Status: row.Status, PasswordChangedAt: row.PasswordChangedAt,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}
