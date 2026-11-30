package position

import (
	"context"

	"keel/server/internal/modules/system/options"
	"keel/server/internal/shared/apperror"
)

// Actor carries the acting principal for auditing columns.
type Actor struct {
	TenantID int64
	UserID   int64
}

// Service implements the position use cases.
type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// List returns one page of positions. The listing is intentionally not
// restricted by data scope, matching the legacy endpoint.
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

// Create adds one position.
func (s *Service) Create(ctx context.Context, actor Actor, input Input) (int64, error) {
	if err := input.Normalize(); err != nil {
		return 0, err
	}
	if err := input.Validate(); err != nil {
		return 0, err
	}
	entry := Position{
		TenantID: actor.TenantID, Code: input.Code, Name: input.Name, Sort: input.Sort, Status: input.Status,
		CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	if err := s.repo.Create(ctx, &entry); err != nil {
		return 0, err
	}
	return entry.ID, nil
}

// Update rewrites one position.
func (s *Service) Update(ctx context.Context, actor Actor, id int64, input Input) error {
	if err := input.Normalize(); err != nil {
		return err
	}
	if err := input.Validate(); err != nil {
		return err
	}
	return s.repo.Update(ctx, Position{
		ID: id, TenantID: actor.TenantID, Code: input.Code, Name: input.Name, Sort: input.Sort,
		Status: input.Status, UpdatedBy: actor.UserID,
	})
}

// Delete removes one position once no user holds it.
func (s *Service) Delete(ctx context.Context, actor Actor, id int64) error {
	assigned, err := s.repo.CountAssignments(ctx, actor.TenantID, id)
	if err != nil {
		return err
	}
	if assigned > 0 {
		return apperror.Conflict("remove the position from its users before deleting it")
	}
	return s.repo.Delete(ctx, actor.TenantID, id)
}
