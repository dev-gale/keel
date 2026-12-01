package dictionary

import (
	"context"
	"time"
)

// TypeRepository persists dictionary types.
type TypeRepository interface {
	List(ctx context.Context, filter TypeFilter) (TypePage, error)
	GetForUpdate(ctx context.Context, id int64) (Type, error)
	Create(ctx context.Context, entry *Type) error
	Update(ctx context.Context, entry Type) error
	Delete(ctx context.Context, id int64) error
	CountItems(ctx context.Context, typeID int64) (int64, error)
}

// ItemRepository persists dictionary items.
type ItemRepository interface {
	List(ctx context.Context, filter ItemFilter) (ItemPage, error)
	Create(ctx context.Context, entry *Item) error
	Update(ctx context.Context, entry Item) error
	Delete(ctx context.Context, id int64) error
	ListEnabledByCode(ctx context.Context, code string) ([]Item, error)
}

// Cache stores enabled items keyed by type code and cache version.
type Cache interface {
	Version(ctx context.Context) (string, error)
	Get(ctx context.Context, code, version string) ([]Item, bool)
	Set(ctx context.Context, code, version string, items []Item, ttl time.Duration)
	Invalidate(ctx context.Context) error
}
