package dictionary

import (
	"context"
	"time"

	"keel/server/internal/platform/outbox"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
)

const cacheTTL = 10 * time.Minute
const invalidationTimeout = time.Second

// Service implements the dictionary use cases.
type Service struct {
	types  TypeRepository
	items  ItemRepository
	cache  Cache
	work   *uow.UnitOfWork
	events *outbox.Repository
}

// Actor carries the acting principal for auditing columns.
type Actor struct {
	UserID   int64
	TenantID int64
}

func NewService(types TypeRepository, items ItemRepository, cache Cache, work *uow.UnitOfWork, events *outbox.Repository) *Service {
	return &Service{types: types, items: items, cache: cache, work: work, events: events}
}

func (s *Service) write(ctx context.Context, tenantID int64, change func(context.Context) error) error {
	return s.work.Do(ctx, func(ctx context.Context) error {
		if err := change(ctx); err != nil {
			return err
		}
		event := outbox.Event{TenantID: tenantID, Kind: outbox.DictInvalidate, Payload: []byte("{}")}
		if err := s.events.Enqueue(ctx, event); err != nil {
			return err
		}
		if s.cache != nil {
			uow.AfterCommit(ctx, func() {
				// The outbox will retry failures without changing the committed response.
				_ = s.HandleInvalidate(context.WithoutCancel(ctx), event)
			})
		}
		return nil
	})
}

func (s *Service) HandleInvalidate(ctx context.Context, event outbox.Event) error {
	ctx, cancel := context.WithTimeout(ctx, invalidationTimeout)
	defer cancel()
	return s.cache.Invalidate(ctx, event.TenantID)
}

func (s *Service) ListTypes(ctx context.Context, actor Actor, filter TypeFilter) (TypePage, error) {
	filter.TenantID = actor.TenantID
	return s.types.List(ctx, filter)
}

func (s *Service) CreateType(ctx context.Context, actor Actor, input TypeInput) (int64, error) {
	if err := input.Validate(); err != nil {
		return 0, err
	}
	entry := Type{
		TenantID: actor.TenantID, Code: input.Code, Name: input.Name, Status: input.Status,
		CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	err := s.write(ctx, actor.TenantID, func(ctx context.Context) error {
		return s.types.Create(ctx, &entry)
	})
	if err != nil {
		return 0, err
	}
	return entry.ID, nil
}

func (s *Service) UpdateType(ctx context.Context, actor Actor, id int64, input TypeInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	entry := Type{
		ID: id, TenantID: actor.TenantID, Code: input.Code, Name: input.Name,
		Status: input.Status, UpdatedBy: actor.UserID,
	}
	return s.write(ctx, actor.TenantID, func(ctx context.Context) error {
		return s.types.Update(ctx, entry)
	})
}

func (s *Service) DeleteType(ctx context.Context, actor Actor, id int64) error {
	return s.write(ctx, actor.TenantID, func(ctx context.Context) error {
		if _, err := s.types.GetForUpdate(ctx, actor.TenantID, id); err != nil {
			return err
		}
		count, err := s.types.CountItems(ctx, actor.TenantID, id)
		if err != nil {
			return err
		}
		if count > 0 {
			return apperror.Conflict("delete dictionary items first")
		}
		return s.types.Delete(ctx, actor.TenantID, id)
	})
}

func (s *Service) ListItems(ctx context.Context, actor Actor, typeID int64, page, pageSize int) (ItemPage, error) {
	return s.items.List(ctx, ItemFilter{TenantID: actor.TenantID, DictTypeID: typeID, Page: page, PageSize: pageSize})
}

func (s *Service) CreateItem(ctx context.Context, actor Actor, input ItemInput) (int64, error) {
	if err := input.Validate(); err != nil {
		return 0, err
	}
	entry := Item{
		TenantID: actor.TenantID, DictTypeID: input.DictTypeID, Label: input.Label, Value: input.Value,
		Color: input.Color, Sort: input.Sort, Status: input.Status,
		CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	err := s.write(ctx, actor.TenantID, func(ctx context.Context) error {
		if _, err := s.types.GetForUpdate(ctx, actor.TenantID, input.DictTypeID); err != nil {
			return err
		}
		return s.items.Create(ctx, &entry)
	})
	if err != nil {
		return 0, err
	}
	return entry.ID, nil
}

func (s *Service) UpdateItem(ctx context.Context, actor Actor, id int64, input ItemInput) error {
	if err := input.Validate(); err != nil {
		return err
	}
	entry := Item{
		ID: id, TenantID: actor.TenantID, DictTypeID: input.DictTypeID, Label: input.Label,
		Value: input.Value, Color: input.Color, Sort: input.Sort, Status: input.Status, UpdatedBy: actor.UserID,
	}
	return s.write(ctx, actor.TenantID, func(ctx context.Context) error {
		if _, err := s.types.GetForUpdate(ctx, actor.TenantID, input.DictTypeID); err != nil {
			return err
		}
		return s.items.Update(ctx, entry)
	})
}

func (s *Service) DeleteItem(ctx context.Context, actor Actor, id int64) error {
	return s.write(ctx, actor.TenantID, func(ctx context.Context) error {
		return s.items.Delete(ctx, actor.TenantID, id)
	})
}

// EnabledByCode optionally bypasses Redis for reads that must see committed database state.
func (s *Service) EnabledByCode(ctx context.Context, actor Actor, code string, bypassCache bool) ([]Item, error) {
	_, inTransaction := uow.Tx(ctx)
	if bypassCache || inTransaction || s.cache == nil {
		return s.items.ListEnabledByCode(ctx, actor.TenantID, code)
	}
	// Pin the version before reading the database so a concurrent fill cannot
	// restore stale data under the version installed by an invalidation.
	version, err := s.cache.Version(ctx, actor.TenantID)
	if err != nil {
		return s.items.ListEnabledByCode(ctx, actor.TenantID, code)
	}
	if cached, ok := s.cache.Get(ctx, actor.TenantID, code, version); ok {
		return cached, nil
	}
	items, err := s.items.ListEnabledByCode(ctx, actor.TenantID, code)
	if err == nil {
		s.cache.Set(ctx, actor.TenantID, code, version, items, cacheTTL)
	}
	return items, err
}
