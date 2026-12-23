package menu

import "context"

// Repository persists menu nodes and their endpoint relations.
type Repository interface {
	List(ctx context.Context) ([]Menu, error)
	Get(ctx context.Context, id int64) (Menu, error)
	// Find loads one node by id; the hierarchy walk also uses it to resolve
	// ancestors.
	Find(ctx context.Context, id int64) (Menu, error)
	Create(ctx context.Context, entry *Menu) error
	Update(ctx context.Context, entry Menu) error
	CountChildren(ctx context.Context, id int64) (int64, error)
	// ChildTypes lists the types of the direct children, used to validate
	// type changes.
	ChildTypes(ctx context.Context, id int64) ([]string, error)
	// ValidateAPIs confirms every endpoint id exists in the API catalogue.
	ValidateAPIs(ctx context.Context, apiIDs []int64) error
	ReplaceAPILinks(ctx context.Context, id int64, apiIDs []int64) error
	DeleteAPILinks(ctx context.Context, id int64) error
	DeleteRoleLinks(ctx context.Context, id int64) error
	Delete(ctx context.Context, id int64) error
}

// Transactor runs a unit of work atomically. The callback receives a
// Repository bound to the open transaction.
type Transactor interface {
	WithinTx(ctx context.Context, work func(ctx context.Context, tx Repository) error) error
}

// AuthzReloader schedules the policy refresh in the current transaction.
type AuthzReloader interface {
	EnqueueReload(ctx context.Context) error
}
