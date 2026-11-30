package role

import (
	"context"
	"log/slog"
	"regexp"

	"keel/server/internal/modules/system/options"
	"keel/server/internal/platform/database"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

const revokeReason = "permissions_changed"

// codePattern mirrors the business code shape enforced for roles.
var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_:.-]{1,99}$`)

// Actor carries the acting principal for auditing columns.
type Actor struct {
	UserID   int64
	TenantID int64
}

// Service implements the role use cases.
type Service struct {
	repo     Repository
	tx       Transactor
	sessions SessionRevoker
	policy   PolicyReloader
}

func NewService(repo Repository, tx Transactor, sessions SessionRevoker, policy PolicyReloader, _ *slog.Logger) *Service {
	return &Service{repo: repo, tx: tx, sessions: sessions, policy: policy}
}

func (s *Service) Options(ctx context.Context, actor Actor, query options.Query) ([]options.View, error) {
	if err := query.Validate(); err != nil {
		return nil, err
	}
	return s.repo.Options(ctx, actor.TenantID, query)
}

func (s *Service) List(ctx context.Context, actor Actor, keyword, status string, page, pageSize int) (RolePage, error) {
	return s.repo.List(ctx, RoleFilter{
		TenantID: actor.TenantID, Keyword: keyword, Status: status, Page: page, PageSize: pageSize,
	})
}

func (s *Service) Get(ctx context.Context, actor Actor, id int64) (RoleDetail, error) {
	return s.repo.Get(ctx, actor.TenantID, id)
}

func (s *Service) Create(ctx context.Context, actor Actor, input Input) (int64, error) {
	if err := input.Normalize(); err != nil {
		return 0, err
	}
	if input.Status == "" {
		input.Status = validate.StatusEnabled
	}
	if input.DataScope == "" {
		input.DataScope = DataScopeSelf
	}
	if !codePattern.MatchString(input.Code) || input.Name == "" {
		return 0, apperror.Invalid("invalid role code or name")
	}
	if err := validate.Status(input.Status); err != nil {
		return 0, err
	}
	if err := validateDataScope(input.DataScope, input.OrgIDs); err != nil {
		return 0, err
	}
	entry := Role{
		TenantID: actor.TenantID, Code: input.Code, Name: input.Name,
		DataScope: input.DataScope, Status: input.Status,
		CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		menuIDs, err := s.completeMenuIDs(ctx, actor.TenantID, input.MenuIDs)
		if err != nil {
			return err
		}
		if err := s.repo.ValidateOrgs(ctx, actor.TenantID, input.OrgIDs); err != nil {
			return err
		}
		if err := s.repo.Create(ctx, &entry); err != nil {
			return err
		}
		if err := s.repo.ReplaceMenus(ctx, actor.TenantID, entry.ID, menuIDs); err != nil {
			return err
		}
		if err := s.repo.ReplaceOrgs(ctx, actor.TenantID, entry.ID, input.OrgIDs); err != nil {
			return err
		}
		return s.policy.EnqueueReload(ctx, actor.TenantID)
	})
	if err != nil {
		return 0, database.DBError(err)
	}
	return entry.ID, nil
}

func (s *Service) Update(ctx context.Context, actor Actor, id int64, input Input) error {
	if err := input.Normalize(); err != nil {
		return err
	}
	current, err := s.repo.Get(ctx, actor.TenantID, id)
	if err != nil {
		return err
	}
	if current.Code == SuperAdminCode && (input.Code != current.Code || input.Status == validate.StatusDisabled) {
		return apperror.Invalid("the super administrator role cannot be renamed or disabled")
	}
	if !codePattern.MatchString(input.Code) || input.Name == "" {
		return apperror.Invalid("invalid role code or name")
	}
	if input.Status == "" {
		input.Status = validate.StatusEnabled
	}
	if input.DataScope == "" {
		input.DataScope = current.DataScope
	}
	if err := validate.Status(input.Status); err != nil {
		return err
	}
	if current.Code == SuperAdminCode && input.DataScope != DataScopeAll {
		return apperror.Invalid("the super administrator role must retain all data scope")
	}
	if err := validateDataScope(input.DataScope, input.OrgIDs); err != nil {
		return err
	}
	changes := RoleChanges{
		Code: input.Code, Name: input.Name, DataScope: input.DataScope,
		Status: input.Status, UpdatedBy: actor.UserID,
	}
	if err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.ValidateOrgs(ctx, actor.TenantID, input.OrgIDs); err != nil {
			return err
		}
		if err := s.repo.Update(ctx, actor.TenantID, id, changes); err != nil {
			return err
		}
		if err := s.repo.ReplaceOrgs(ctx, actor.TenantID, id, input.OrgIDs); err != nil {
			return err
		}
		return s.revokeRoleUsers(ctx, actor.TenantID, id)
	}); err != nil {
		return database.DBError(err)
	}
	return nil
}

func (s *Service) SetStatus(ctx context.Context, actor Actor, id int64, input StatusInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	return database.DBError(s.tx.WithinTx(ctx, func(ctx context.Context) error {
		current, err := s.repo.Get(ctx, actor.TenantID, id)
		if err != nil {
			return err
		}
		if current.Code == SuperAdminCode && input.Status == validate.StatusDisabled {
			return apperror.Invalid("the super administrator role cannot be disabled")
		}
		if err := s.repo.SetStatus(ctx, actor.TenantID, id, input.Status, actor.UserID); err != nil {
			return err
		}
		return s.revokeRoleUsers(ctx, actor.TenantID, id)
	}))
}

func (s *Service) AssignMenus(ctx context.Context, actor Actor, id int64, input MenuIDsInput) error {
	return database.DBError(s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := s.repo.Get(ctx, actor.TenantID, id); err != nil {
			return err
		}
		menuIDs, err := s.completeMenuIDs(ctx, actor.TenantID, input.MenuIDs)
		if err != nil {
			return err
		}
		if err := s.repo.ReplaceMenus(ctx, actor.TenantID, id, menuIDs); err != nil {
			return err
		}
		return s.revokeRoleUsers(ctx, actor.TenantID, id)
	}))
}

func (s *Service) Delete(ctx context.Context, actor Actor, id int64) error {
	current, err := s.repo.Get(ctx, actor.TenantID, id)
	if err != nil {
		return err
	}
	if current.Code == SuperAdminCode {
		return apperror.Invalid("the super administrator role cannot be deleted")
	}
	assigned, err := s.repo.CountUsers(ctx, actor.TenantID, id)
	if err != nil {
		return err
	}
	if assigned > 0 {
		return apperror.Conflict("remove the role from its users before deleting it")
	}
	if err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.DeleteMenus(ctx, actor.TenantID, id); err != nil {
			return err
		}
		if err := s.repo.Delete(ctx, actor.TenantID, id); err != nil {
			return err
		}
		return s.policy.EnqueueReload(ctx, actor.TenantID)
	}); err != nil {
		return database.DBError(err)
	}
	return nil
}

func (s *Service) revokeRoleUsers(ctx context.Context, tenantID, roleID int64) error {
	userIDs, err := s.repo.UserIDs(ctx, tenantID, roleID)
	if err != nil {
		return err
	}
	if len(userIDs) > 0 {
		if err := s.sessions.RevokeUsersSessions(ctx, userIDs, revokeReason); err != nil {
			return err
		}
	}
	return s.policy.EnqueueReload(ctx, tenantID)
}

func (s *Service) completeMenuIDs(ctx context.Context, tenantID int64, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	parents, err := s.repo.MenuParents(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	result := make([]int64, 0, len(ids))
	added := make(map[int64]bool, len(ids))
	for _, id := range ids {
		var path []int64
		seen := make(map[int64]bool)
		for !added[id] {
			parent, exists := parents[id]
			if id < 1 || !exists {
				return nil, apperror.Invalid("one or more related records do not exist")
			}
			if seen[id] {
				return nil, apperror.Invalid("menu hierarchy cannot contain a cycle")
			}
			seen[id] = true
			path = append(path, id)
			if parent == nil {
				break
			}
			id = *parent
		}
		for _, id := range path {
			added[id] = true
		}
		result = append(result, path...)
	}
	return result, nil
}

func validateDataScope(scope string, orgIDs []int64) error {
	switch scope {
	case DataScopeAll, DataScopeOrg, DataScopeOrgChildren, DataScopeSelf:
		return nil
	case DataScopeCustomOrg:
		if len(orgIDs) == 0 {
			return apperror.Invalid("custom_org data scope requires at least one organization")
		}
		return nil
	default:
		return apperror.Invalid("invalid data scope")
	}
}

func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	result := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}
