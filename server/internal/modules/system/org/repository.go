package org

import (
	"context"

	"keel/server/internal/platform/datascope"
)

// OrgRepository persists the organization tree.
type OrgRepository interface {
	List(ctx context.Context, tenantID int64, scope datascope.Scope) ([]Org, error)
	GetScoped(ctx context.Context, tenantID, id int64, scope datascope.Scope) (Org, error)
	Get(ctx context.Context, tenantID, id int64) (Org, error)
	Create(ctx context.Context, entry *Org) error
	Update(ctx context.Context, entry Org) error
	CountChildren(ctx context.Context, tenantID, id int64) (int64, error)
	CountUsers(ctx context.Context, tenantID, orgID int64) (int64, error)
	Delete(ctx context.Context, tenantID, id int64) error
}

// Transactor runs a unit of work inside one database transaction.
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
