package audit

import (
	"context"
	"time"
)

type Repository interface {
	Create(ctx context.Context, entry LogEntry) error
	CreateBatch(ctx context.Context, entries []LogEntry) error
	List(ctx context.Context, filter LogFilter) (LogPage, error)
	DeleteBefore(ctx context.Context, logType string, before time.Time, batch int) (int64, error)
}
