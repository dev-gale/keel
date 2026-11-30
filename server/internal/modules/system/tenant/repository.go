package tenant

import (
	"context"
	"time"
)

// Repository persists tenant packages and tenants. Platform reads and writes
// must run on the control connection; implementations receive a context that
// already carries it.
type Repository interface {
	ListPackages(ctx context.Context, tenantID int64) ([]Package, error)
	CreatePackage(ctx context.Context, entry *Package) error
	UpdatePackage(ctx context.Context, entry Package) error

	ListTenants(ctx context.Context) ([]Tenant, error)
	WithinTx(ctx context.Context, fn func(context.Context) error) error
	UpdateTenant(ctx context.Context, entry Tenant) error
	// Provision clones menu/API/role templates into a new tenant inside one
	// transaction and creates its administrator account.
	Provision(ctx context.Context, spec ProvisionSpec) (CreateResult, error)
}

// ProvisionSpec carries the validated inputs of one tenant provisioning.
type ProvisionSpec struct {
	Name          string
	Code          string
	PackageID     int64
	ExpiresAt     *time.Time
	OrgName       string
	AdminUsername string
	AdminNickname string
	PasswordHash  string
	ActorID       int64
}

// PolicyReloader refreshes the authorization policy after provisioning.
type PolicyReloader interface {
	Reload(ctx context.Context, notify bool) error
}

// SessionRevoker terminates every session of a tenant when it is disabled.
type SessionRevoker interface {
	RevokeTenantSessions(ctx context.Context, tenantID int64, reason string) error
}

// Passwords hashes and validates administrator passwords.
type Passwords interface {
	HashPassword(password string) (string, error)
	ValidatePassword(password string, minLength int) error
	MinLength() int
}
