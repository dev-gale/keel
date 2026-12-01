package user

import (
	"context"
	"time"
)

// Repository persists users, their role/position relations and the shared PO
// kernel rows they reference.
type Repository interface {
	List(ctx context.Context, filter UserFilter) (UserPage, error)
	GetScoped(ctx context.Context, id int64, scope ScopeFilter) (User, error)
	Create(ctx context.Context, entry *User) error
	Update(ctx context.Context, id int64, changes UserChanges) error
	SetStatus(ctx context.Context, id int64, status string, actorID int64) error
	SetPassword(ctx context.Context, id int64, passwordHash string, changedAt time.Time, actorID int64) error
	Delete(ctx context.Context, id int64) error

	RoleIDs(ctx context.Context, userID int64) ([]int64, error)
	PositionIDs(ctx context.Context, userID int64) ([]int64, error)
	ReplaceRoles(ctx context.Context, userID int64, roleIDs []int64) error
	ReplacePositions(ctx context.Context, userID int64, positionIDs []int64) error
	DeleteRelations(ctx context.Context, userID int64) error

	ValidateOrgs(ctx context.Context, ids []int64) error
	ValidateRoles(ctx context.Context, ids []int64) error
	ValidatePositions(ctx context.Context, ids []int64) error

	Decorate(ctx context.Context, userIDs, orgIDs []int64) Links
}

// Transactor runs a unit of work inside one database transaction.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// SessionRevoker terminates the active sessions of one user.
type SessionRevoker interface {
	RevokeUserSessions(ctx context.Context, userID int64, reason string) error
}

// PolicyReloader refreshes the authorization policy from its backing store.
type PolicyReloader interface {
	EnqueueReload(ctx context.Context) error
}

// Passwords hashes, verifies and validates account passwords.
type Passwords interface {
	HashPassword(password string) (string, error)
	VerifyPassword(password, encoded string) bool
	ValidatePassword(password string, minLength int) error
	MinLength() int
}

// MFAResetter clears the enrolled second factors of one user.
type MFAResetter interface {
	ResetMFA(ctx context.Context, userID int64) error
}
