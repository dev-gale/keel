package position

import (
	"context"

	"keel/server/internal/modules/system/options"
)

// Repository persists positions and their user assignments.
type Repository interface {
	Options(ctx context.Context, query options.Query) ([]options.View, error)
	List(ctx context.Context, filter Filter) (Page, error)
	Create(ctx context.Context, entry *Position) error
	Update(ctx context.Context, entry Position) error
	CountAssignments(ctx context.Context, positionID int64) (int64, error)
	Delete(ctx context.Context, id int64) error
}
