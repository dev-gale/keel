package user

import (
	"regexp"
	"strings"
	"time"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

// usernamePattern mirrors the account name shape enforced for users.
var usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,64}$`)

// CreateInput is the create payload for a user.
type CreateInput struct {
	Username    string  `json:"username"`
	Password    string  `json:"password"`
	Nickname    string  `json:"nickname"`
	Email       string  `json:"email"`
	Phone       string  `json:"phone"`
	Avatar      string  `json:"avatar"`
	OrgID       *int64  `json:"org_id"`
	Status      string  `json:"status"`
	RoleIDs     []int64 `json:"role_ids"`
	PositionIDs []int64 `json:"position_ids"`
}

// Normalize applies the mandatory-field and account-name rules in the legacy
// order. Password strength and status are validated by the service so a weak
// password is still reported before an invalid status.
func (in *CreateInput) Normalize() error {
	if in.Username == "" || in.Password == "" {
		return apperror.Invalid("invalid request body")
	}
	in.Username = strings.ToLower(strings.TrimSpace(in.Username))
	if !usernamePattern.MatchString(in.Username) {
		return apperror.Invalid("username must be 3-64 characters using letters, numbers, dot, underscore or dash")
	}
	in.Nickname = strings.TrimSpace(in.Nickname)
	in.Email = strings.TrimSpace(in.Email)
	in.Phone = strings.TrimSpace(in.Phone)
	return nil
}

// UpdateInput is the partial update payload for a user. Absent fields are nil
// and leave the stored value untouched.
type UpdateInput struct {
	Username    *string  `json:"username"`
	Nickname    *string  `json:"nickname"`
	Email       *string  `json:"email"`
	Phone       *string  `json:"phone"`
	Avatar      *string  `json:"avatar"`
	OrgID       *int64   `json:"org_id"`
	Status      *string  `json:"status"`
	RoleIDs     *[]int64 `json:"role_ids"`
	PositionIDs *[]int64 `json:"position_ids"`
}

// Normalize keeps the payload untouched: every rule is applied by the service
// in the same order as the legacy transaction so error precedence is stable.
func (in *UpdateInput) Normalize() error { return nil }

// StatusInput is the status change payload.
type StatusInput struct {
	Status string `json:"status"`
}

// Normalize rejects an empty status, which the legacy binding treated as an
// undecodable body.
func (in *StatusInput) Normalize() error {
	if in.Status == "" {
		return apperror.Invalid("invalid request body")
	}
	return validate.Status(in.Status)
}

// PasswordInput is the administrator password reset payload.
type PasswordInput struct {
	Password string `json:"password"`
}

// Normalize rejects an empty password, which the legacy binding treated as an
// undecodable body. Strength rules run in the service after scope checks.
func (in *PasswordInput) Normalize() error {
	if in.Password == "" {
		return apperror.Invalid("invalid request body")
	}
	return nil
}

// RoleIDsInput is the role assignment payload.
type RoleIDsInput struct {
	RoleIDs []int64 `json:"role_ids"`
}

// Normalize accepts duplicates and out-of-range ids: the grant writer rejects
// them together with the existence check.
func (in *RoleIDsInput) Normalize() error { return nil }

// View is the decorated API projection of one user row.
type View struct {
	ID                int64      `json:"id"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	CreatedBy         int64      `json:"created_by"`
	UpdatedBy         int64      `json:"updated_by"`
	OrgID             *int64     `json:"org_id"`
	Username          string     `json:"username"`
	Nickname          string     `json:"nickname"`
	Email             string     `json:"email"`
	Phone             string     `json:"phone"`
	Avatar            string     `json:"avatar"`
	Status            string     `json:"status"`
	PasswordChangedAt *time.Time `json:"password_changed_at"`
	OrgName           string     `json:"org_name"`
	RoleIDs           []int64    `json:"role_ids"`
	RoleNames         []string   `json:"role_names"`
	PositionIDs       []int64    `json:"position_ids"`
	PositionNames     []string   `json:"position_names"`
}

// IDView is returned by create endpoints.
type IDView struct {
	ID int64 `json:"id"`
}
