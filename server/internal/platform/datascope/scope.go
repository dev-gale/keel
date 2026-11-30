package datascope

import (
	"context"
	"strings"

	"gorm.io/gorm"

	"keel/server/internal/shared/contextx"
)

type Scope struct {
	All    bool
	Self   bool
	UserID int64
	OrgIDs []int64
}

type Resolver struct {
	db *gorm.DB
}

type roleScopeRow struct {
	RoleID    int64
	Code      string
	DataScope string
}

type orgRow struct {
	ID       int64
	ParentID *int64
}

func NewResolver(db *gorm.DB) *Resolver {
	return &Resolver{db: db}
}

func (r *Resolver) Resolve(ctx context.Context, principal contextx.Principal) (Scope, error) {
	scope := Scope{UserID: principal.UserID}
	if principal.IsSuper {
		scope.All = true
		return scope, nil
	}
	var roles []roleScopeRow
	if err := r.db.WithContext(ctx).Table("sys_user_roles ur").
		Select("r.id AS role_id, r.code, r.data_scope").
		Joins("JOIN sys_roles r ON r.id = ur.role_id AND r.tenant_id = ur.tenant_id").
		Where("ur.user_id = ? AND ur.tenant_id = ? AND r.status = 'enabled' AND r.deleted_at IS NULL", principal.UserID, principal.TenantID).
		Scan(&roles).Error; err != nil {
		return scope, err
	}
	if len(roles) == 0 {
		return scope, nil
	}
	needsOwnOrg := false
	needsOrgTree := false
	roleIDs := make([]int64, 0, len(roles))
	orgSet := map[int64]struct{}{}
	for _, role := range roles {
		if role.Code == "super_admin" {
			scope.All = true
			return scope, nil
		}
		roleIDs = append(roleIDs, role.RoleID)
		switch role.DataScope {
		case "all":
			scope.All = true
			return scope, nil
		case "self":
			scope.Self = true
		case "org":
			needsOwnOrg = true
		case "org_children":
			needsOwnOrg = true
			needsOrgTree = true
		}
	}
	var userOrg struct {
		OrgID *int64
	}
	if needsOwnOrg {
		if err := r.db.WithContext(ctx).Table("sys_users").Select("org_id").
			Where("id = ? AND tenant_id = ?", principal.UserID, principal.TenantID).Scan(&userOrg).Error; err != nil {
			return scope, err
		}
		if userOrg.OrgID != nil {
			orgSet[*userOrg.OrgID] = struct{}{}
		}
	}
	var customOrgs []int64
	if err := r.db.WithContext(ctx).Table("sys_role_orgs").
		Where("tenant_id = ? AND role_id IN ?", principal.TenantID, roleIDs).
		Pluck("org_id", &customOrgs).Error; err != nil {
		return scope, err
	}
	for _, orgID := range customOrgs {
		orgSet[orgID] = struct{}{}
	}
	if needsOrgTree && userOrg.OrgID != nil {
		var orgs []orgRow
		if err := r.db.WithContext(ctx).Table("sys_orgs").
			Select("id, parent_id").
			Where("tenant_id = ? AND deleted_at IS NULL", principal.TenantID).
			Scan(&orgs).Error; err != nil {
			return scope, err
		}
		children := make(map[int64][]int64)
		for _, org := range orgs {
			if org.ParentID != nil {
				children[*org.ParentID] = append(children[*org.ParentID], org.ID)
			}
		}
		queue := []int64{*userOrg.OrgID}
		visited := map[int64]struct{}{}
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			if _, seen := visited[current]; seen {
				continue
			}
			visited[current] = struct{}{}
			orgSet[current] = struct{}{}
			queue = append(queue, children[current]...)
		}
	}
	for orgID := range orgSet {
		scope.OrgIDs = append(scope.OrgIDs, orgID)
	}
	return scope, nil
}

func (s Scope) Empty() bool {
	return !s.All && !s.Self && len(s.OrgIDs) == 0
}

func (s Scope) UserCondition(alias string) (string, []any) {
	if s.All {
		return "", nil
	}
	clauses := make([]string, 0, 2)
	args := make([]any, 0, 2)
	if s.Self {
		clauses = append(clauses, alias+".id = ?")
		args = append(args, s.UserID)
	}
	if len(s.OrgIDs) > 0 {
		clauses = append(clauses, alias+".org_id IN ?")
		args = append(args, s.OrgIDs)
	}
	if len(clauses) == 0 {
		return "1 = 0", nil
	}
	return "(" + strings.Join(clauses, " OR ") + ")", args
}

func (s Scope) OrgCondition(alias string) (string, []any) {
	if s.All {
		return "", nil
	}
	if len(s.OrgIDs) == 0 {
		return "1 = 0", nil
	}
	return alias + ".id IN ?", []any{s.OrgIDs}
}

func (s Scope) ExistsUserCondition(userIDColumn string) (string, []any) {
	if s.All {
		return "", nil
	}
	condition, args := s.UserCondition("scope_user")
	if condition == "1 = 0" {
		return condition, nil
	}
	return "EXISTS (SELECT 1 FROM sys_users scope_user WHERE scope_user.id = " + userIDColumn + " AND " + condition + ")", args
}

func (s Scope) CanAccessOrg(orgID *int64) bool {
	if s.All {
		return true
	}
	if orgID == nil {
		return false
	}
	for _, allowed := range s.OrgIDs {
		if allowed == *orgID {
			return true
		}
	}
	return false
}
