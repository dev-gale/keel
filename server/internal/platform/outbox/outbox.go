// Package outbox provides durable, at-least-once event delivery.
package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"time"

	"gorm.io/gorm"

	"keel/server/internal/platform/uow"
)

const (
	SessionPurgeRedis = "session.purge_redis"
	AuthzReload       = "authz.reload"
	DictInvalidate    = "dict.invalidate"
)

var validKinds = map[string]struct{}{SessionPurgeRedis: {}, AuthzReload: {}, DictInvalidate: {}}

type Event struct {
	ID        int64
	TenantID  int64
	Kind      string
	Payload   json.RawMessage
	Attempts  int
	NextRunAt time.Time
	DoneAt    *time.Time
	LastError string
	CreatedAt time.Time
}

func (e Event) Validate() error {
	if e.TenantID < 1 {
		return fmt.Errorf("outbox: tenant_id must be positive")
	}
	if _, ok := validKinds[e.Kind]; !ok {
		return fmt.Errorf("outbox: unsupported event kind %q", e.Kind)
	}
	if !json.Valid(e.Payload) {
		return fmt.Errorf("outbox: payload must be valid JSON")
	}
	return nil
}

type Repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) *Repository { return &Repository{db: db} }

func (r *Repository) Enqueue(ctx context.Context, event Event) error {
	if err := event.Validate(); err != nil {
		return err
	}
	next := event.NextRunAt
	if next.IsZero() {
		next = time.Now().UTC()
	}
	// 必须与业务写入共用同一事务：有环境事务时 join，否则自洽提交。
	db := r.db
	if tx, ok := uow.Tx(ctx); ok {
		db = tx
	}
	return db.WithContext(ctx).Exec(`INSERT INTO outbox_events
		(tenant_id, kind, payload, attempts, next_run_at, created_at)
		VALUES (?, ?, ?::jsonb, 0, ?, now())`, event.TenantID, event.Kind, []byte(event.Payload), next).Error
}

type Store interface {
	Claim(ctx context.Context, limit int) ([]Event, error)
	MarkDone(ctx context.Context, id int64) error
	MarkFailure(ctx context.Context, id int64, err error, next time.Time) error
}

func (r *Repository) Claim(ctx context.Context, limit int) ([]Event, error) {
	if limit < 1 {
		return nil, fmt.Errorf("outbox: claim limit must be positive")
	}
	var events []Event
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Raw(`SELECT id, tenant_id, kind, payload, attempts, next_run_at, done_at, last_error, created_at
			FROM outbox_events WHERE done_at IS NULL AND next_run_at <= now()
			ORDER BY id FOR UPDATE SKIP LOCKED LIMIT ?`, limit).Scan(&events).Error; err != nil {
			return err
		}
		for i := range events {
			if err := tx.Exec(`UPDATE outbox_events SET attempts = attempts + 1 WHERE id = ?`, events[i].ID).Error; err != nil {
				return err
			}
			events[i].Attempts++
		}
		return nil
	})
	return events, err
}

func (r *Repository) MarkDone(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Exec(`UPDATE outbox_events SET done_at = now(), last_error = NULL WHERE id = ?`, id).Error
}

func (r *Repository) Pending(ctx context.Context, kind string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&Event{}).Table("outbox_events").
		Where("kind = ? AND done_at IS NULL", kind).Count(&count).Error
	return count, err
}

func (r *Repository) MarkFailure(ctx context.Context, id int64, eventErr error, next time.Time) error {
	return r.db.WithContext(ctx).Exec(`UPDATE outbox_events SET last_error = ?, next_run_at = ? WHERE id = ?`, eventErr.Error(), next, id).Error
}

type Handler func(context.Context, Event) error
type Metrics interface{ OutboxFailed() }

type Worker struct {
	store       Store
	handlers    map[string]Handler
	interval    time.Duration
	batchSize   int
	maxAttempts int
	metrics     Metrics
	logger      *slog.Logger
}

type WorkerOptions struct {
	Interval    time.Duration
	BatchSize   int
	MaxAttempts int
	Metrics     Metrics
	Logger      *slog.Logger
}

func NewWorker(store Store, handlers map[string]Handler, opts WorkerOptions) *Worker {
	if opts.Interval <= 0 {
		opts.Interval = time.Second
	}
	if opts.BatchSize <= 0 {
		opts.BatchSize = 20
	}
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = 10
	}
	if opts.Logger == nil {
		opts.Logger = slog.Default()
	}
	return &Worker{store: store, handlers: handlers, interval: opts.Interval, batchSize: opts.BatchSize,
		maxAttempts: opts.MaxAttempts, metrics: opts.Metrics, logger: opts.Logger}
}

func (w *Worker) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(w.interval)
		defer ticker.Stop()
		_ = w.RunOnce(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_ = w.RunOnce(ctx)
			}
		}
	}()
}

func (w *Worker) RunOnce(ctx context.Context) error {
	events, err := w.store.Claim(ctx, w.batchSize)
	if err != nil {
		return err
	}
	for _, event := range events {
		handler, ok := w.handlers[event.Kind]
		if !ok {
			err = fmt.Errorf("no handler for %s", event.Kind)
		} else {
			err = handler(ctx, event)
		}
		if err == nil {
			if markErr := w.store.MarkDone(ctx, event.ID); markErr != nil {
				return markErr
			}
			continue
		}
		if event.Attempts >= w.maxAttempts {
			if w.metrics != nil {
				w.metrics.OutboxFailed()
			}
			w.logger.Error("outbox event exceeded retry limit", "event_id", event.ID, "kind", event.Kind, "attempts", event.Attempts, "error", err)
		}
		delay := time.Duration(math.Min(float64(time.Hour), float64(time.Second)*math.Pow(2, float64(event.Attempts-1))))
		if markErr := w.store.MarkFailure(ctx, event.ID, err, time.Now().UTC().Add(delay)); markErr != nil {
			return markErr
		}
	}
	return nil
}
