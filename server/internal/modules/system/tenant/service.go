package tenant

import (
	"context"

	"keel/server/internal/shared/apperror"
)

// Actor carries the platform administrator identity.
type Actor struct {
	UserID   int64
	TenantID int64
	IsSuper  bool
}

// Service implements the tenant management use cases.
type Service struct {
	repo      Repository
	policy    PolicyReloader
	sessions  SessionRevoker
	passwords Passwords
	enabled   bool
}

func NewService(repo Repository, policy PolicyReloader, sessions SessionRevoker, passwords Passwords, enabled bool) *Service {
	return &Service{repo: repo, policy: policy, sessions: sessions, passwords: passwords, enabled: enabled}
}

func (s *Service) requirePlatformAdmin(actor Actor) error {
	if !s.enabled {
		return apperror.NotFound("tenant feature is disabled")
	}
	if !actor.IsSuper {
		return apperror.Forbidden("platform administrator permission is required")
	}
	return nil
}

func (s *Service) ListPackages(ctx context.Context, actor Actor) ([]Package, error) {
	if !s.enabled {
		return nil, apperror.NotFound("tenant feature is disabled")
	}
	if !actor.IsSuper {
		return nil, apperror.Forbidden("platform administrator permission is required")
	}
	return s.repo.ListPackages(ctx, actor.TenantID)
}

func (s *Service) CreatePackage(ctx context.Context, actor Actor, input PackageInput) (int64, error) {
	if err := s.requirePlatformAdmin(actor); err != nil {
		return 0, err
	}
	if err := input.Normalize(); err != nil {
		return 0, err
	}
	entry := Package{
		TenantID: actor.TenantID, Name: input.Name, Code: input.Code,
		LimitsJSON: input.LimitsJSON, Status: input.Status,
		CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	if err := s.repo.CreatePackage(ctx, &entry); err != nil {
		return 0, err
	}
	return entry.ID, nil
}

func (s *Service) UpdatePackage(ctx context.Context, actor Actor, id int64, input PackageInput) error {
	if err := s.requirePlatformAdmin(actor); err != nil {
		return err
	}
	if err := input.Normalize(); err != nil {
		return err
	}
	return s.repo.UpdatePackage(ctx, Package{
		ID: id, TenantID: actor.TenantID, Name: input.Name, Code: input.Code,
		LimitsJSON: input.LimitsJSON, Status: input.Status, UpdatedBy: actor.UserID,
	})
}

func (s *Service) ListTenants(ctx context.Context, actor Actor) ([]Tenant, error) {
	if !s.enabled {
		return nil, apperror.NotFound("tenant feature is disabled")
	}
	if !actor.IsSuper {
		return nil, apperror.Forbidden("platform administrator permission is required")
	}
	return s.repo.ListTenants(ctx)
}

func (s *Service) UpdateTenant(ctx context.Context, actor Actor, id int64, input TenantInput) error {
	if err := s.requirePlatformAdmin(actor); err != nil {
		return err
	}
	if err := input.Normalize(); err != nil {
		return err
	}
	return s.repo.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.repo.UpdateTenant(ctx, Tenant{
			ID: id, Name: input.Name, PackageID: input.PackageID,
			Status: input.Status, ExpiresAt: input.ExpiresAt, UpdatedBy: actor.UserID,
		}); err != nil {
			return err
		}
		if input.Status == "disabled" {
			return s.sessions.RevokeTenantSessions(ctx, id, "tenant_disabled")
		}
		return nil
	})
}

// Create provisions a tenant and its administrator in one transaction.
func (s *Service) Create(ctx context.Context, actor Actor, input CreateInput) (CreateResult, error) {
	if err := s.requirePlatformAdmin(actor); err != nil {
		return CreateResult{}, err
	}
	if err := input.Normalize(); err != nil {
		return CreateResult{}, err
	}
	if err := s.passwords.ValidatePassword(input.AdminPassword, s.passwords.MinLength()); err != nil {
		return CreateResult{}, apperror.Invalid(err.Error())
	}
	hash, err := s.passwords.HashPassword(input.AdminPassword)
	if err != nil {
		return CreateResult{}, err
	}
	packageID := int64(1)
	if input.PackageID != nil {
		packageID = *input.PackageID
	}
	result, err := s.repo.Provision(ctx, ProvisionSpec{
		Name: input.Name, Code: input.Code, PackageID: packageID, ExpiresAt: input.ExpiresAt,
		OrgName: input.OrgName, AdminUsername: input.AdminUsername, AdminNickname: input.AdminNickname,
		PasswordHash: hash, ActorID: actor.UserID,
	})
	if err != nil {
		return CreateResult{}, err
	}
	if err := s.policy.Reload(ctx, true); err != nil {
		return CreateResult{}, apperror.Wrap(apperror.CodeInternal, 500, "permission policy reload failed", err)
	}
	return result, nil
}
