package mfa

import "time"

// Challenge is the Redis payload buffering a pending MFA step.
type Challenge struct {
	UserID    int64     `json:"user_id"`
	TenantID  int64     `json:"tenant_id"`
	UserSV    int64     `json:"user_sv"`
	Kind      string    `json:"kind"`
	ExpiresAt time.Time `json:"expires_at"`
}

// ChallengeInfo is the public description of a pending challenge.
type ChallengeInfo struct {
	Username  string    `json:"username"`
	Kind      string    `json:"kind"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Setup is the TOTP enrollment payload.
type Setup struct {
	Secret     string `json:"secret"`
	OTPAuthURL string `json:"otpauth_url"`
}

// FactorView describes the active TOTP factor.
type FactorView struct {
	Type        string     `json:"type"`
	ConfirmedAt *time.Time `json:"confirmed_at"`
	LastUsedAt  *time.Time `json:"last_used_at"`
}

// IdentityView describes one linked external identity.
type IdentityView struct {
	Provider  string    `json:"provider"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// SecurityInfo aggregates the account security snapshot.
type SecurityInfo struct {
	MFAEnabled             bool           `json:"mfa_enabled"`
	MFARequired            bool           `json:"mfa_required"`
	Factor                 *FactorView    `json:"factor,omitempty"`
	RecoveryCodesRemaining int64          `json:"recovery_codes_remaining"`
	Identities             []IdentityView `json:"identities"`
}
