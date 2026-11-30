package job

import (
	"context"
	"time"
)

// Repository persists scheduling tasks and their runs.
type Repository interface {
	List(ctx context.Context, filter Filter) (Page, error)
	Get(ctx context.Context, tenantID, id int64) (Task, error)
	GetScoped(ctx context.Context, tenantID, id int64, filter Filter) (Task, error)
	Create(ctx context.Context, entry *Task) error
	Update(ctx context.Context, entry Task) error
	Delete(ctx context.Context, tenantID, id int64) error
	SetStatus(ctx context.Context, tenantID, id int64, status string, actorID int64) (int64, error)
	ListEnabled(ctx context.Context) ([]Task, error)

	CreateRun(ctx context.Context, run *Run) error
	UpdateRun(ctx context.Context, run Run) error
	ListRuns(ctx context.Context, filter RunFilter) (RunPage, error)
	GetRun(ctx context.Context, tenantID, id int64) (Run, error)
}

// Locker provides the distributed single-flight lock used per task.
type Locker interface {
	Acquire(ctx context.Context, key, token string, ttl time.Duration) (bool, error)
	Release(ctx context.Context, key, token string)
	SetNX(ctx context.Context, key, value string, ttl time.Duration) (bool, error)
}

// Metrics receives job run counters; nil implementations are ignored.
type Metrics interface {
	JobFinished(result string)
}
