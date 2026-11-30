package user

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"keel/server/internal/platform/database"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

const revokeReason = "permissions_changed"

// Actor carries the acting principal for auditing columns and self-service
// guards.
type Actor struct {
	UserID   int64
	TenantID int64
}

// Service implements the user use cases.
type Service struct {
	repo      Repository
	tx        Transactor
	sessions  SessionRevoker
	policy    PolicyReloader
	passwords Passwords
	mfa       MFAResetter
	clock     func() time.Time
}

func NewService(repo Repository, tx Transactor, sessions SessionRevoker, policy PolicyReloader, passwords Passwords, mfa MFAResetter, _ *slog.Logger) *Service {
	return &Service{
		repo: repo, tx: tx, sessions: sessions, policy: policy,
		passwords: passwords, mfa: mfa, clock: time.Now,
	}
}

func (s *Service) List(ctx context.Context, actor Actor, filter UserFilter, page, pageSize int) (UserPage, error) {
	filter.TenantID = actor.TenantID
	filter.Page = page
	filter.PageSize = pageSize
	return s.repo.List(ctx, filter)
}

func (s *Service) Get(ctx context.Context, actor Actor, id int64, scope ScopeFilter) (UserRow, error) {
	entry, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope)
	if err != nil {
		return UserRow{}, err
	}
	rows := s.decorate(ctx, []User{entry})
	return rows[0], nil
}

func (s *Service) Create(ctx context.Context, actor Actor, input CreateInput, scope ScopeFilter) (int64, error) {
	if err := input.Normalize(); err != nil {
		return 0, err
	}
	if err := s.passwords.ValidatePassword(input.Password, s.passwords.MinLength()); err != nil {
		return 0, apperror.Invalid(err.Error())
	}
	if input.Status == "" {
		input.Status = validate.StatusEnabled
	}
	if err := validate.Status(input.Status); err != nil {
		return 0, err
	}
	if !scope.All {
		if input.OrgID == nil || !canAccessOrg(scope, input.OrgID) {
			return 0, apperror.Forbidden("data scope does not permit creating a user in this organization")
		}
		if len(input.RoleIDs) > 0 {
			return 0, apperror.Forbidden("data scope does not permit assigning roles")
		}
	}
	hash, err := s.passwords.HashPassword(input.Password)
	if err != nil {
		return 0, err
	}
	entry := User{
		TenantID: actor.TenantID, OrgID: input.OrgID, Username: input.Username, PasswordHash: hash,
		Nickname: input.Nickname, Email: input.Email, Phone: input.Phone, Avatar: input.Avatar,
		Status: input.Status, CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	if err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if input.OrgID != nil {
			if err := s.repo.ValidateOrgs(ctx, actor.TenantID, []int64{*input.OrgID}); err != nil {
				return err
			}
		}
		if err := s.repo.ValidateRoles(ctx, actor.TenantID, input.RoleIDs); err != nil {
			return err
		}
		if err := s.repo.ValidatePositions(ctx, actor.TenantID, input.PositionIDs); err != nil {
			return err
		}
		if err := s.repo.Create(ctx, &entry); err != nil {
			return err
		}
		if err := s.repo.ReplaceRoles(ctx, actor.TenantID, entry.ID, input.RoleIDs); err != nil {
			return err
		}
		if err := s.repo.ReplacePositions(ctx, actor.TenantID, entry.ID, input.PositionIDs); err != nil {
			return err
		}
		if len(input.RoleIDs) > 0 {
			return s.policy.EnqueueReload(ctx, actor.TenantID)
		}
		return nil
	}); err != nil {
		return 0, database.DBError(err)
	}
	return entry.ID, nil
}

func (s *Service) Update(ctx context.Context, actor Actor, id int64, input UpdateInput, scope ScopeFilter) error {
	if err := input.Normalize(); err != nil {
		return err
	}
	if id == actor.UserID && input.Status != nil && *input.Status == validate.StatusDisabled {
		return apperror.Invalid("you cannot disable your own account")
	}
	var rolesChanged bool
	revoke := (input.Status != nil && *input.Status == validate.StatusDisabled) || (input.Username != nil && id == actor.UserID)
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
			return err
		}
		if input.OrgID != nil && !canAccessOrg(scope, input.OrgID) {
			return apperror.Forbidden("data scope does not permit moving the user to this organization")
		}
		changes := UserChanges{UpdatedBy: actor.UserID}
		if input.Username != nil {
			username := strings.ToLower(strings.TrimSpace(*input.Username))
			if !usernamePattern.MatchString(username) {
				return apperror.Invalid("invalid username")
			}
			changes.Username = &username
		}
		if input.Nickname != nil {
			value := strings.TrimSpace(*input.Nickname)
			changes.Nickname = &value
		}
		if input.Email != nil {
			value := strings.TrimSpace(*input.Email)
			changes.Email = &value
		}
		if input.Phone != nil {
			value := strings.TrimSpace(*input.Phone)
			changes.Phone = &value
		}
		if input.Avatar != nil {
			changes.Avatar = input.Avatar
		}
		if input.OrgID != nil {
			if err := s.repo.ValidateOrgs(ctx, actor.TenantID, []int64{*input.OrgID}); err != nil {
				return err
			}
			changes.OrgID = input.OrgID
		}
		if input.Status != nil {
			if err := validate.Status(*input.Status); err != nil {
				return err
			}
			changes.Status = input.Status
		}
		if err := s.repo.Update(ctx, actor.TenantID, id, changes); err != nil {
			return err
		}
		if input.RoleIDs == nil && input.PositionIDs == nil {
			if revoke {
				return s.revokeSessions(ctx, id)
			}
			return nil
		}
		currentRoleIDs, err := s.repo.RoleIDs(ctx, actor.TenantID, id)
		if err != nil {
			return err
		}
		currentPositionIDs, err := s.repo.PositionIDs(ctx, actor.TenantID, id)
		if err != nil {
			return err
		}
		newRoleIDs := currentRoleIDs
		newPositionIDs := currentPositionIDs
		if input.RoleIDs != nil {
			newRoleIDs = uniqueIDs(*input.RoleIDs)
			if err := s.repo.ValidateRoles(ctx, actor.TenantID, newRoleIDs); err != nil {
				return err
			}
			rolesChanged = !sameIDs(currentRoleIDs, newRoleIDs)
			if !scope.All && rolesChanged {
				return apperror.Forbidden("data scope does not permit changing user roles")
			}
		}
		if input.PositionIDs != nil {
			newPositionIDs = uniqueIDs(*input.PositionIDs)
			if err := s.repo.ValidatePositions(ctx, actor.TenantID, newPositionIDs); err != nil {
				return err
			}
		}
		if err := s.repo.ReplaceRoles(ctx, actor.TenantID, id, newRoleIDs); err != nil {
			return err
		}
		if err := s.repo.ReplacePositions(ctx, actor.TenantID, id, newPositionIDs); err != nil {
			return err
		}
		if rolesChanged {
			if err := s.policy.EnqueueReload(ctx, actor.TenantID); err != nil {
				return err
			}
		}
		if revoke || rolesChanged {
			return s.revokeSessions(ctx, id)
		}
		return nil
	})
	if err != nil {
		return database.DBError(err)
	}
	return nil
}

func (s *Service) Delete(ctx context.Context, actor Actor, id int64, scope ScopeFilter) error {
	if id == actor.UserID {
		return apperror.Invalid("you cannot delete your own account")
	}
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
		return err
	}
	if err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.revokeSessions(ctx, id); err != nil {
			return err
		}
		if err := s.repo.DeleteRelations(ctx, actor.TenantID, id); err != nil {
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

func (s *Service) AssignRoles(ctx context.Context, actor Actor, id int64, input RoleIDsInput, scope ScopeFilter) error {
	if err := input.Normalize(); err != nil {
		return err
	}
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
		return err
	}
	if err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.ValidateRoles(ctx, actor.TenantID, input.RoleIDs); err != nil {
			return err
		}
		if err := s.revokeSessions(ctx, id); err != nil {
			return err
		}
		if err := s.repo.ReplaceRoles(ctx, actor.TenantID, id, uniqueIDs(input.RoleIDs)); err != nil {
			return err
		}
		return s.policy.EnqueueReload(ctx, actor.TenantID)
	}); err != nil {
		return database.DBError(err)
	}
	return nil
}

func (s *Service) SetStatus(ctx context.Context, actor Actor, id int64, input StatusInput, scope ScopeFilter) error {
	if err := input.Normalize(); err != nil {
		return err
	}
	if id == actor.UserID && input.Status == validate.StatusDisabled {
		return apperror.Invalid("you cannot disable your own account")
	}
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
		return err
	}
	return database.DBError(s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.SetStatus(ctx, actor.TenantID, id, input.Status, actor.UserID); err != nil {
			return err
		}
		if input.Status == validate.StatusDisabled {
			return s.revokeSessions(ctx, id)
		}
		return nil
	}))
}

func (s *Service) ResetPassword(ctx context.Context, actor Actor, id int64, input PasswordInput, scope ScopeFilter) error {
	if err := input.Normalize(); err != nil {
		return err
	}
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
		return err
	}
	if err := s.passwords.ValidatePassword(input.Password, s.passwords.MinLength()); err != nil {
		return apperror.Invalid(err.Error())
	}
	hash, err := s.passwords.HashPassword(input.Password)
	if err != nil {
		return err
	}
	return database.DBError(s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.SetPassword(ctx, actor.TenantID, id, hash, s.clock(), actor.UserID); err != nil {
			return err
		}
		return s.sessions.RevokeUserSessions(ctx, id, "password_reset")
	}))
}

func (s *Service) ResetMFA(ctx context.Context, actor Actor, id int64, scope ScopeFilter) error {
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
		return err
	}
	return s.mfa.ResetMFA(ctx, id)
}

func (s *Service) RevokeSessions(ctx context.Context, actor Actor, id int64, scope ScopeFilter) error {
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
		return err
	}
	return s.sessions.RevokeUserSessions(ctx, id, "administrator_revoked")
}

// Decorate enriches a batch of users with organization, role and position
// names for the API projection.
func (s *Service) Decorate(ctx context.Context, entries []User) []UserRow {
	return s.decorate(ctx, entries)
}

func (s *Service) decorate(ctx context.Context, entries []User) []UserRow {
	if len(entries) == 0 {
		return []UserRow{}
	}
	ids := make([]int64, 0, len(entries))
	orgIDs := make([]int64, 0)
	for _, entry := range entries {
		ids = append(ids, entry.ID)
		if entry.OrgID != nil {
			orgIDs = append(orgIDs, *entry.OrgID)
		}
	}
	links := s.repo.Decorate(ctx, ids, orgIDs)
	rows := make([]UserRow, 0, len(entries))
	for _, entry := range entries {
		row := UserRow{
			User: entry, RoleIDs: []int64{}, RoleNames: []string{},
			PositionIDs: []int64{}, PositionNames: []string{},
		}
		if entry.OrgID != nil {
			row.OrgName = links.Orgs[*entry.OrgID]
		}
		for _, link := range links.Roles {
			if link.UserID == entry.ID {
				row.RoleIDs = append(row.RoleIDs, link.RoleID)
				row.RoleNames = append(row.RoleNames, link.RoleName)
			}
		}
		for _, link := range links.Positions {
			if link.UserID == entry.ID {
				row.PositionIDs = append(row.PositionIDs, link.PositionID)
				row.PositionNames = append(row.PositionNames, link.PositionName)
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func (s *Service) revokeSessions(ctx context.Context, userID int64) error {
	return s.sessions.RevokeUserSessions(ctx, userID, revokeReason)
}

func canAccessOrg(scope ScopeFilter, orgID *int64) bool {
	if scope.All {
		return true
	}
	if orgID == nil || len(scope.OrgIDs) == 0 {
		return false
	}
	for _, allowed := range scope.OrgIDs {
		if allowed == *orgID {
			return true
		}
	}
	return false
}

func sameIDs(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[int64]struct{}, len(a))
	for _, id := range a {
		set[id] = struct{}{}
	}
	for _, id := range b {
		if _, ok := set[id]; !ok {
			return false
		}
	}
	return true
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
