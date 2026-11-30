package menu

import (
	"context"

	"keel/server/internal/shared/apperror"
)

// Actor carries the requesting principal.
type Actor struct {
	TenantID int64
	UserID   int64
}

// maxDepth bounds the ancestor walk so a corrupt tree cannot spin forever.
const maxDepth = 50

// Service implements the menu use cases.
type Service struct {
	repo   Repository
	tx     Transactor
	policy AuthzReloader
}

func NewService(repo Repository, tx Transactor, policy AuthzReloader) *Service {
	return &Service{repo: repo, tx: tx, policy: policy}
}

// List returns the tenant tree, or the flat listing when flat is requested.
func (s *Service) List(ctx context.Context, actor Actor, flat bool) ([]Menu, error) {
	menus, err := s.repo.List(ctx, actor.TenantID)
	if err != nil {
		return nil, err
	}
	if flat {
		return menus, nil
	}
	return BuildTree(menus, nil), nil
}

// Get loads one node together with its endpoint ids.
func (s *Service) Get(ctx context.Context, actor Actor, id int64) (Menu, error) {
	return s.repo.Get(ctx, actor.TenantID, id)
}

// Create inserts a node and its endpoint relations, then reloads the policy.
func (s *Service) Create(ctx context.Context, actor Actor, input MenuInput) (int64, error) {
	if err := input.Normalize(); err != nil {
		return 0, err
	}
	node := Menu{
		TenantID: actor.TenantID, ParentID: input.ParentID, Type: input.Type, Code: input.Code,
		Name: input.Name, Path: input.Path, Component: input.Component, PermCode: input.PermCode,
		Icon: input.Icon, Sort: input.Sort, Visible: input.VisibleValue(), Status: input.Status,
		CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	if err := s.tx.WithinTx(ctx, func(ctx context.Context, tx Repository) error {
		if err := checkParent(ctx, tx, actor.TenantID, 0, input.ParentID, input.Type); err != nil {
			return err
		}
		if err := tx.ValidateAPIs(ctx, actor.TenantID, input.APIIDs); err != nil {
			return err
		}
		if err := tx.Create(ctx, &node); err != nil {
			return err
		}
		if err := tx.ReplaceAPILinks(ctx, actor.TenantID, node.ID, input.APIIDs); err != nil {
			return err
		}
		return s.policy.EnqueueReload(ctx, actor.TenantID)
	}); err != nil {
		return 0, err
	}
	return node.ID, nil
}

// Update rewrites a node and its endpoint relations, then reloads the policy.
func (s *Service) Update(ctx context.Context, actor Actor, id int64, input MenuInput) error {
	if err := input.Normalize(); err != nil {
		return err
	}
	node := Menu{
		ID: id, TenantID: actor.TenantID, ParentID: input.ParentID, Type: input.Type, Code: input.Code,
		Name: input.Name, Path: input.Path, Component: input.Component, PermCode: input.PermCode,
		Icon: input.Icon, Sort: input.Sort, Visible: input.VisibleValue(), Status: input.Status,
		UpdatedBy: actor.UserID,
	}
	return s.tx.WithinTx(ctx, func(ctx context.Context, tx Repository) error {
		if _, err := tx.Find(ctx, actor.TenantID, id); err != nil {
			return err
		}
		if err := checkParent(ctx, tx, actor.TenantID, id, input.ParentID, input.Type); err != nil {
			return err
		}
		if err := tx.ValidateAPIs(ctx, actor.TenantID, input.APIIDs); err != nil {
			return err
		}
		if err := tx.Update(ctx, node); err != nil {
			return err
		}
		if err := tx.ReplaceAPILinks(ctx, actor.TenantID, id, input.APIIDs); err != nil {
			return err
		}
		return s.policy.EnqueueReload(ctx, actor.TenantID)
	})
}

// Delete removes a leaf node and its relations, then reloads the policy.
func (s *Service) Delete(ctx context.Context, actor Actor, id int64) error {
	return s.tx.WithinTx(ctx, func(ctx context.Context, tx Repository) error {
		children, err := tx.CountChildren(ctx, actor.TenantID, id)
		if err != nil {
			return err
		}
		if children > 0 {
			return apperror.Conflict("delete child menus first")
		}
		if err := tx.DeleteAPILinks(ctx, actor.TenantID, id); err != nil {
			return err
		}
		if err := tx.DeleteRoleLinks(ctx, actor.TenantID, id); err != nil {
			return err
		}
		if err := tx.Delete(ctx, actor.TenantID, id); err != nil {
			return err
		}
		return s.policy.EnqueueReload(ctx, actor.TenantID)
	})
}

// checkParent validates the requested parent against cycles and type rank.
func checkParent(ctx context.Context, repo Repository, tenantID, selfID int64, parentID *int64, childType string) error {
	if parentID == nil {
		return nil
	}
	if *parentID == selfID {
		return apperror.Invalid("menu cannot be its own parent")
	}
	current := *parentID
	for depth := 0; depth < maxDepth; depth++ {
		parent, err := repo.Find(ctx, tenantID, current)
		if err != nil {
			return apperror.Invalid("parent menu not found")
		}
		if parent.ID == selfID {
			return apperror.Invalid("menu hierarchy cannot contain a cycle")
		}
		rank := map[string]int{TypeDirectory: 0, TypeMenu: 1, TypeButton: 2}
		if rank[parent.Type] >= rank[childType] {
			return apperror.Invalid("invalid parent menu type")
		}
		if parent.ParentID == nil {
			return nil
		}
		current = *parent.ParentID
	}
	return apperror.Invalid("menu hierarchy is too deep")
}
