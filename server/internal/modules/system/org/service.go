package org

import (
	"context"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/shared/apperror"
)

// maxHierarchyDepth bounds the parent walk so a corrupted tree cannot loop.
const maxHierarchyDepth = 50

// Actor carries the acting principal for auditing columns.
type Actor struct {
	TenantID int64
	UserID   int64
}

// Service implements the organization use cases.
type Service struct {
	repo OrgRepository
	tx   Transactor
}

func NewService(repo OrgRepository, tx Transactor) *Service {
	return &Service{repo: repo, tx: tx}
}

// List returns the accessible organizations as a tree.
func (s *Service) List(ctx context.Context, actor Actor, scope datascope.Scope) ([]Org, error) {
	entries, err := s.repo.List(ctx, actor.TenantID, scope)
	if err != nil {
		return nil, err
	}
	return buildTree(entries), nil
}

// Create adds one organization node.
func (s *Service) Create(ctx context.Context, actor Actor, scope datascope.Scope, input Input) (int64, error) {
	if err := input.Normalize(); err != nil {
		return 0, err
	}
	if !scope.All && input.ParentID == nil {
		return 0, apperror.Forbidden("data scope does not permit creating a root organization")
	}
	if err := input.Validate(); err != nil {
		return 0, err
	}
	if input.ParentID != nil && !scope.CanAccessOrg(input.ParentID) {
		return 0, apperror.Forbidden("data scope does not permit this parent organization")
	}
	entry := Org{
		TenantID: actor.TenantID, ParentID: input.ParentID, Name: input.Name, Code: input.Code,
		Sort: input.Sort, Status: input.Status,
		CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.validateParent(ctx, actor.TenantID, 0, input.ParentID); err != nil {
			return err
		}
		return s.repo.Create(ctx, &entry)
	})
	if err != nil {
		return 0, err
	}
	return entry.ID, nil
}

// Update rewrites one organization node inside the data scope.
func (s *Service) Update(ctx context.Context, actor Actor, scope datascope.Scope, id int64, input Input) error {
	if err := input.Normalize(); err != nil {
		return err
	}
	if err := input.Validate(); err != nil {
		return err
	}
	if input.ParentID != nil && !scope.CanAccessOrg(input.ParentID) {
		return apperror.Forbidden("data scope does not permit this parent organization")
	}
	return s.tx.WithinTx(ctx, func(ctx context.Context) error {
		existing, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope)
		if err != nil {
			return err
		}
		if !scope.All && input.ParentID == nil && existing.ParentID != nil {
			return apperror.Forbidden("data scope does not permit moving an organization to the root")
		}
		if err := s.validateParent(ctx, actor.TenantID, id, input.ParentID); err != nil {
			return err
		}
		existing.ParentID = input.ParentID
		existing.Name = input.Name
		existing.Code = input.Code
		existing.Sort = input.Sort
		existing.Status = input.Status
		existing.UpdatedBy = actor.UserID
		return s.repo.Update(ctx, existing)
	})
}

// Delete removes one organization node once it is a leaf without users.
func (s *Service) Delete(ctx context.Context, actor Actor, scope datascope.Scope, id int64) error {
	if _, err := s.repo.GetScoped(ctx, actor.TenantID, id, scope); err != nil {
		return err
	}
	children, _ := s.repo.CountChildren(ctx, actor.TenantID, id)
	if children > 0 {
		return apperror.Conflict("delete child organizations first")
	}
	users, _ := s.repo.CountUsers(ctx, actor.TenantID, id)
	if users > 0 {
		return apperror.Conflict("organization is assigned to users")
	}
	return s.repo.Delete(ctx, actor.TenantID, id)
}

// validateParent rejects self-parenting, cycles and missing parents.
func (s *Service) validateParent(ctx context.Context, tenantID, selfID int64, parentID *int64) error {
	if parentID == nil {
		return nil
	}
	if *parentID == selfID {
		return apperror.Invalid("organization cannot be its own parent")
	}
	current := *parentID
	for depth := 0; depth < maxHierarchyDepth; depth++ {
		parent, err := s.repo.Get(ctx, tenantID, current)
		if err != nil {
			return apperror.Invalid("parent organization not found")
		}
		if parent.ID == selfID {
			return apperror.Invalid("organization hierarchy cannot contain a cycle")
		}
		if parent.ParentID == nil {
			return nil
		}
		current = *parent.ParentID
	}
	return apperror.Invalid("organization hierarchy is too deep")
}

// buildTree nests the flat scoped list. Nodes whose parent falls outside the
// visible set are promoted to roots so no granted organization disappears.
func buildTree(entries []Org) []Org {
	included := make(map[int64]struct{}, len(entries))
	for _, entry := range entries {
		included[entry.ID] = struct{}{}
	}
	children := make(map[int64][]Org)
	roots := make([]Org, 0)
	for _, entry := range entries {
		if entry.ParentID == nil {
			roots = append(roots, entry)
			continue
		}
		if _, ok := included[*entry.ParentID]; !ok {
			roots = append(roots, entry)
			continue
		}
		children[*entry.ParentID] = append(children[*entry.ParentID], entry)
	}
	var attach func(entry Org) Org
	attach = func(entry Org) Org {
		for _, child := range children[entry.ID] {
			entry.Children = append(entry.Children, attach(child))
		}
		return entry
	}
	for i := range roots {
		roots[i] = attach(roots[i])
	}
	return roots
}
