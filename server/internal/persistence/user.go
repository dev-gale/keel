package persistence

import (
	"time"
)

type User struct {
	SoftAuditBase
	OrgID             *int64     `json:"org_id"`
	Username          string     `json:"username"`
	PasswordHash      string     `json:"-"`
	Nickname          string     `json:"nickname"`
	Email             string     `json:"email"`
	Phone             string     `json:"phone"`
	Avatar            string     `json:"avatar"`
	Status            string     `json:"status"`
	SecurityVersion   int64      `json:"-"`
	PasswordChangedAt *time.Time `json:"password_changed_at"`
}

func (User) TableName() string { return "sys_users" }

type UserPosition struct {
	TenantID   int64 `gorm:"primaryKey"`
	UserID     int64 `gorm:"primaryKey"`
	PositionID int64 `gorm:"primaryKey"`
}

func (UserPosition) TableName() string { return "sys_user_positions" }

type UserRole struct {
	TenantID int64 `gorm:"primaryKey"`
	UserID   int64 `gorm:"primaryKey"`
	RoleID   int64 `gorm:"primaryKey"`
}

func (UserRole) TableName() string { return "sys_user_roles" }

type AuthSession struct {
	Base
	TenantID          int64      `json:"-"`
	UserID            int64      `json:"user_id"`
	DeviceName        string     `json:"device_name"`
	IP                string     `json:"ip"`
	UserAgent         string     `json:"user_agent"`
	LastSeenAt        time.Time  `json:"last_seen_at"`
	AbsoluteExpiresAt time.Time  `json:"absolute_expires_at"`
	RevokedAt         *time.Time `json:"revoked_at"`
	RevokeReason      string     `json:"revoke_reason"`
	PlatformSession   bool       `json:"-"`
	UserSV            int64      `json:"-"`
	TenantSV          int64      `json:"-"`
	AccessPendingAt   *time.Time `json:"-"`
}

func (AuthSession) TableName() string { return "auth_sessions" }

type AuthProvider struct {
	Base
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Issuer      string `json:"issuer"`
	ClientID    string `json:"client_id"`
	ScopesJSON  string `json:"-"`
	Status      string `json:"status"`
}

func (AuthProvider) TableName() string { return "auth_providers" }

type AuthIdentity struct {
	Base
	TenantID int64  `json:"-"`
	Provider string `json:"provider"`
	Subject  string `json:"-"`
	UserID   int64  `json:"user_id"`
	Email    string `json:"email"`
}

func (AuthIdentity) TableName() string { return "auth_identities" }

type AuthFactor struct {
	Base
	TenantID        int64      `json:"-"`
	UserID          int64      `json:"user_id"`
	Type            string     `json:"type"`
	SecretEncrypted string     `json:"-"`
	Status          string     `json:"status"`
	ConfirmedAt     *time.Time `json:"confirmed_at"`
	LastUsedAt      *time.Time `json:"last_used_at"`
}

func (AuthFactor) TableName() string { return "auth_factors" }

type AuthRecoveryCode struct {
	Base
	TenantID int64      `json:"-"`
	UserID   int64      `json:"user_id"`
	CodeHash string     `json:"-"`
	UsedAt   *time.Time `json:"used_at"`
}

func (AuthRecoveryCode) TableName() string { return "auth_recovery_codes" }

type AuthRefreshToken struct {
	Base
	TenantID     int64      `json:"-"`
	SessionID    int64      `json:"session_id"`
	TokenHash    string     `json:"-"`
	Generation   int        `json:"generation"`
	ExpiresAt    time.Time  `json:"expires_at"`
	UsedAt       *time.Time `json:"used_at"`
	RevokedAt    *time.Time `json:"revoked_at"`
	ReplacedByID *int64     `json:"-"`
}

func (AuthRefreshToken) TableName() string { return "auth_refresh_tokens" }
