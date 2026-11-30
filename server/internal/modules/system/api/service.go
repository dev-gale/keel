package api

import (
	"context"

	"keel/server/internal/modules/system/options"
	"keel/server/internal/shared/apperror"
)

// Actor carries the requesting principal.
type Actor struct {
	TenantID int64
	UserID   int64
}

// Service implements the API catalogue use cases.
type Service struct {
	repo   Repository
	tx     Transactor
	policy AuthzReloader
}

func NewService(repo Repository, tx Transactor, policy AuthzReloader) *Service {
	return &Service{repo: repo, tx: tx, policy: policy}
}

// List returns one page of catalogued endpoints.
func (s *Service) Options(ctx context.Context, actor Actor, query options.Query) ([]options.View, error) {
	if err := query.Validate(); err != nil {
		return nil, err
	}
	return s.repo.Options(ctx, actor.TenantID, query)
}

func (s *Service) List(ctx context.Context, actor Actor, filter Filter) (Page, error) {
	filter.TenantID = actor.TenantID
	return s.repo.List(ctx, filter)
}

// Create registers a new endpoint and refreshes the permission policy.
func (s *Service) Create(ctx context.Context, actor Actor, input APIInput) (int64, error) {
	if err := input.Normalize(); err != nil {
		return 0, err
	}
	entry := API{
		TenantID: actor.TenantID, Method: input.Method, Path: input.Path, Name: input.Name,
		GroupName: input.GroupName, Status: input.Status,
		CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	if err := s.repo.Create(ctx, &entry); err != nil {
		return 0, err
	}
	if err := s.reload(ctx); err != nil {
		return 0, err
	}
	return entry.ID, nil
}

// Update rewrites an endpoint and refreshes the permission policy.
func (s *Service) Update(ctx context.Context, actor Actor, id int64, input APIInput) error {
	if err := input.Normalize(); err != nil {
		return err
	}
	entry := API{
		ID: id, TenantID: actor.TenantID, Method: input.Method, Path: input.Path, Name: input.Name,
		GroupName: input.GroupName, Status: input.Status, UpdatedBy: actor.UserID,
	}
	if err := s.repo.Update(ctx, entry); err != nil {
		return err
	}
	return s.reload(ctx)
}

// Delete removes an endpoint together with its menu relations.
func (s *Service) Delete(ctx context.Context, actor Actor, id int64) error {
	if err := s.tx.WithinTx(ctx, func(tx Repository) error {
		if err := tx.DeleteLinks(ctx, actor.TenantID, id); err != nil {
			return err
		}
		return tx.Delete(ctx, actor.TenantID, id)
	}); err != nil {
		return err
	}
	return s.reload(ctx)
}

func (s *Service) reload(ctx context.Context) error {
	if err := s.policy.Reload(ctx, true); err != nil {
		return apperror.Wrap(apperror.CodeInternal, 500, "permission policy reload failed", err)
	}
	return nil
}
