package session

import "time"

// AccessTokenInfo is the payload cached in Redis for one issued access token.
type AccessTokenInfo struct {
	UserID          int64     `json:"user_id"`
	TenantID        int64     `json:"tenant_id"`
	SessionID       int64     `json:"session_id"`
	UserSV          int64     `json:"user_sv"`
	TenantSV        int64     `json:"tenant_sv"`
	Username        string    `json:"username"`
	Nickname        string    `json:"nickname"`
	Roles           []string  `json:"roles"`
	IsSuper         bool      `json:"is_super"`
	PlatformSession bool      `json:"platform_session"`
	ExpiresAt       time.Time `json:"expires_at"`
}

type RevokeResult struct {
	Revoked      int
	PendingPurge bool
}

// UserView is the user projection embedded in profiles.
type UserView struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Nickname string `json:"nickname"`
	Email    string `json:"email"`
	Phone    string `json:"phone"`
	Avatar   string `json:"avatar"`
	OrgID    *int64 `json:"org_id"`
	Status   string `json:"status"`
}

// MenuNode is one node of the navigable menu tree.
type MenuNode struct {
	ID        int64      `json:"id"`
	ParentID  *int64     `json:"parent_id"`
	Type      string     `json:"type"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	Path      string     `json:"path"`
	Component string     `json:"component"`
	Icon      string     `json:"icon"`
	Sort      int        `json:"sort"`
	Children  []MenuNode `json:"children,omitempty"`
}

// Profile is the effective identity, permission and menu snapshot.
type Profile struct {
	User        UserView       `json:"user"`
	Roles       []string       `json:"roles"`
	Permissions []string       `json:"permissions"`
	Menus       []MenuNode     `json:"menus"`
	Features    map[string]any `json:"features"`
}

// LoginResult is the outcome of every authentication path.
type LoginResult struct {
	AccessToken       string    `json:"access_token,omitempty"`
	AccessExpiresAt   time.Time `json:"access_expires_at,omitzero"`
	RefreshToken      string    `json:"-"`
	Profile           Profile   `json:"profile,omitempty"`
	MFARequired       bool      `json:"mfa_required,omitempty"`
	MFAChallengeType  string    `json:"mfa_challenge_type,omitempty"`
	MFAChallengeToken string    `json:"mfa_challenge_token,omitempty"`
	RecoveryCodes     []string  `json:"recovery_codes,omitempty"`
}

// SessionView is one active session row exposed to the account UI.
type SessionView struct {
	ID         int64      `json:"id"`
	DeviceName string     `json:"device_name"`
	IP         string     `json:"ip"`
	UserAgent  string     `json:"user_agent"`
	LastSeenAt time.Time  `json:"last_seen_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	Current    bool       `json:"current"`
	RevokedAt  *time.Time `json:"revoked_at"`
}
