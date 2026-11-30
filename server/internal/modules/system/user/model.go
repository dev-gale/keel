package user

import "time"

// User is the user aggregate root.
type User struct {
	ID                int64
	TenantID          int64
	OrgID             *int64
	Username          string
	PasswordHash      string
	Nickname          string
	Email             string
	Phone             string
	Avatar            string
	Status            string
	PasswordChangedAt *time.Time
	CreatedBy         int64
	UpdatedBy         int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

// UserFilter narrows the user listing query.
type UserFilter struct {
	TenantID int64
	Keyword  string
	Status   string
	// OrgID stays a raw string so an unparsable value keeps failing in the
	// database exactly as the legacy query did.
	OrgID    string
	Page     int
	PageSize int
	Scope    ScopeFilter
}

// ScopeFilter mirrors the data scope restriction resolved for the caller.
// OrgIDs is kept alongside the SQL condition so organization write checks do
// not need a second scope lookup.
type ScopeFilter struct {
	All          bool
	Condition    string
	ConditionArg []any
	OrgIDs       []int64
}

// UserChanges carries the mutable columns of one user update. Nil fields are
// left untouched, matching the pointer semantics of the legacy payload.
type UserChanges struct {
	Username  *string
	Nickname  *string
	Email     *string
	Phone     *string
	Avatar    *string
	OrgID     *int64
	Status    *string
	UpdatedBy int64
}

// RoleLink is one user-role assignment joined with the role name.
type RoleLink struct {
	UserID   int64
	RoleID   int64
	RoleName string
}

// PositionLink is one user-position assignment joined with the position name.
type PositionLink struct {
	UserID       int64
	PositionID   int64
	PositionName string
}

// Links carries the decoration data of a batch of user rows.
type Links struct {
	Roles     []RoleLink
	Positions []PositionLink
	Orgs      map[int64]string
}

// UserRow is the decorated projection of one user.
type UserRow struct {
	User
	OrgName       string
	RoleIDs       []int64
	RoleNames     []string
	PositionIDs   []int64
	PositionNames []string
}

// UserPage carries one page of users.
type UserPage struct {
	Items []User
	Total int64
}
