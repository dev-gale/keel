package tenant

import "time"

// Package is the tenant plan aggregate.
type Package struct {
	ID         int64
	TenantID   int64
	Name       string
	Code       string
	LimitsJSON string
	Status     string
	CreatedBy  int64
	UpdatedBy  int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Tenant is the tenant aggregate.
type Tenant struct {
	ID        int64
	TenantID  int64
	Name      string
	Code      string
	PackageID *int64
	Status    string
	ExpiresAt *time.Time
	CreatedBy int64
	UpdatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CreateResult is returned after provisioning a new tenant.
type CreateResult struct {
	ID            int64
	Code          string
	AdminUsername string
}
