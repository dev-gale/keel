package role

import (
	"context"

	"keel/server/internal/modules/system/options"
)

// Repository persists roles and their menu/org grants.
type Repository interface {
	Options(ctx context.Context, tenantID int64, query options.Query) ([]options.View, error)
	List(ctx context.Context, filter RoleFilter) (RolePage, error)
	Get(ctx context.Context, tenantID, id int64) (RoleDetail, error)
	Create(ctx context.Context, entry *Role) error
	Update(ctx context.Context, tenantID, id int64, changes RoleChanges) error
	SetStatus(ctx context.Context, tenantID, id int64, status string, actorID int64) error
	Delete(ctx context.Context, tenantID, id int64) error
	DeleteMenus(ctx context.Context, tenantID, roleID int64) error
	ReplaceMenus(ctx context.Context, tenantID, roleID int64, menuIDs []int64) error
	ReplaceOrgs(ctx context.Context, tenantID, roleID int64, orgIDs []int64) error
	UserIDs(ctx context.Context, tenantID, roleID int64) ([]int64, error)
	CountUsers(ctx context.Context, tenantID, roleID int64) (int64, error)
	MenuParents(ctx context.Context, tenantID int64) (map[int64]*int64, error)
	ValidateOrgs(ctx context.Context, tenantID int64, ids []int64) error
}

// RoleChanges carries the mutable columns of one role update.
type RoleChanges struct {
	Code      string
	Name      string
	DataScope string
	Status    string
	UpdatedBy int64
}

// Transactor runs a unit of work inside one database transaction.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// SessionRevoker terminates the active sessions of affected users.
type SessionRevoker interface {
	RevokeUsersSessions(ctx context.Context, userIDs []int64, reason string) error
}

// PolicyReloader schedules the policy refresh in the current transaction.
type PolicyReloader interface {
	EnqueueReload(ctx context.Context, tenantID int64) error
}
