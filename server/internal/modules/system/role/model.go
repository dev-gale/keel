package role

import "time"

// Data scope values accepted by the role aggregate.
const (
	DataScopeAll         = "all"
	DataScopeOrg         = "org"
	DataScopeOrgChildren = "org_children"
	DataScopeSelf        = "self"
	DataScopeCustomOrg   = "custom_org"
)

// SuperAdminCode is the built-in role that must never be renamed, disabled or
// deleted.
const SuperAdminCode = "super_admin"

// Role is the role aggregate root.
type Role struct {
	ID        int64
	TenantID  int64
	Code      string
	Name      string
	DataScope string
	Status    string
	UserCount int64
	CreatedBy int64
	UpdatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// RoleDetail carries the aggregate together with its menu and organization
// grants.
type RoleDetail struct {
	Role
	MenuIDs []int64
	OrgIDs  []int64
}

// RoleFilter narrows the role listing query.
type RoleFilter struct {
	TenantID int64
	Keyword  string
	Status   string
	Page     int
	PageSize int
}

// RolePage carries one page of roles.
type RolePage struct {
	Items []Role
	Total int64
}
