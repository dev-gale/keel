package app

import (
	"context"

	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/authz"
	"keel/server/internal/platform/observability"
)

// metricsAdapter bridges observability metrics onto the file module port so the
// module never imports the platform package directly.
type metricsAdapter struct {
	metrics *observability.Metrics
}

func (m metricsAdapter) StorageFailed() {
	if m.metrics != nil {
		m.metrics.StorageFailed()
	}
}

func (m metricsAdapter) FileScanned(status string) {
	if m.metrics != nil {
		m.metrics.FileScanned(status)
	}
}

func (m metricsAdapter) JobFinished(result string) {
	if m.metrics != nil {
		m.metrics.JobFinished(result)
	}
}

// sessionRevokerAdapter bridges the auth service onto the system submodule port.
type sessionRevokerAdapter struct {
	auth *auth.Service
}

func (a sessionRevokerAdapter) RevokeUserSessions(ctx context.Context, userID int64, reason string) error {
	return a.auth.RevokeUserSessions(ctx, userID, reason)
}

func (a sessionRevokerAdapter) RevokeUsersSessions(ctx context.Context, userIDs []int64, reason string) error {
	return a.auth.RevokeUsersSessions(ctx, userIDs, reason)
}

// policyReloaderAdapter bridges the authz service onto the system submodule port.
type policyReloaderAdapter struct {
	authz *authz.Service
}

func (a policyReloaderAdapter) Reload(ctx context.Context, notify bool) error {
	return a.authz.Reload(ctx, notify)
}

func (a policyReloaderAdapter) EnqueueReload(ctx context.Context, tenantID int64) error {
	return a.authz.EnqueueReload(ctx, tenantID)
}

// passwordAdapter bridges the auth password helpers onto the system port.
type passwordAdapter struct {
	minLength int
}

func (a passwordAdapter) HashPassword(password string) (string, error) {
	return auth.HashPassword(password)
}

func (a passwordAdapter) VerifyPassword(password, encoded string) bool {
	return auth.VerifyPassword(password, encoded)
}

func (a passwordAdapter) ValidatePassword(password string, minLength int) error {
	return auth.ValidatePassword(password, minLength)
}

func (a passwordAdapter) MinLength() int { return a.minLength }

// tenantRevokerAdapter bridges tenant-wide session revocation onto the
// tenant submodule port.
type tenantRevokerAdapter struct {
	auth *auth.Service
}

func (a tenantRevokerAdapter) RevokeTenantSessions(ctx context.Context, tenantID int64, reason string) error {
	return a.auth.RevokeTenantSessions(ctx, tenantID, reason)
}

// mfaResetterAdapter bridges the auth MFA reset onto the system port.
type mfaResetterAdapter struct {
	auth *auth.Service
}

func (a mfaResetterAdapter) ResetMFA(ctx context.Context, userID int64) error {
	return a.auth.ResetMFA(ctx, userID)
}
