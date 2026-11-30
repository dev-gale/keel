package api

import (
	"context"

	"keel/server/internal/modules/system/options"
)

// Repository persists the API endpoint catalogue.
type Repository interface {
	Options(ctx context.Context, tenantID int64, query options.Query) ([]options.View, error)
	List(ctx context.Context, filter Filter) (Page, error)
	Create(ctx context.Context, entry *API) error
	Update(ctx context.Context, entry API) error
	// DeleteLinks removes the menu relations of one endpoint.
	DeleteLinks(ctx context.Context, tenantID, apiID int64) error
	Delete(ctx context.Context, tenantID, id int64) error
}

// Transactor runs a unit of work atomically. The callback receives a
// Repository bound to the open transaction.
type Transactor interface {
	WithinTx(ctx context.Context, work func(tx Repository) error) error
}

// AuthzReloader rebuilds the casbin policy after the catalogue changes.
type AuthzReloader interface {
	Reload(ctx context.Context, notify bool) error
}
