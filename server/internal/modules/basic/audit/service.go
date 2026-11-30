package audit

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"keel/server/internal/platform/database"
	"keel/server/internal/platform/observability"
)

const queueSize = 2048
const writeBatchSize = 32
const writeBatchDelay = 25 * time.Millisecond

// Service owns the audit write queue and the log cleanup use case.
type Service struct {
	repo             Repository
	logger           *slog.Logger
	queue            chan LogEntry
	done             chan struct{}
	mu               sync.RWMutex
	closed           bool
	metrics          *observability.Metrics
	lastQueueWarning atomic.Int64
}

func NewService(logger *slog.Logger, repo Repository) *Service {
	return NewObservedService(logger, repo, nil)
}

func NewObservedService(logger *slog.Logger, repo Repository, metrics *observability.Metrics) *Service {
	s := &Service{repo: repo, logger: logger, queue: make(chan LogEntry, queueSize), done: make(chan struct{}), metrics: metrics}
	if metrics != nil {
		metrics.RegisterAuditDepth(func() int { return len(s.queue) })
	}
	go s.consume()
	return s
}

// Close stops accepting writes and drains the queue.
func (s *Service) Close() {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.queue)
	}
	s.mu.Unlock()
	<-s.done
}

func (s *Service) enqueue(entry LogEntry) {
	s.mu.RLock()
	if s.closed {
		s.mu.RUnlock()
		if s.metrics != nil {
			s.metrics.AuditDropped()
		}
		return
	}
	select {
	case s.queue <- entry:
		s.mu.RUnlock()
	default:
		s.mu.RUnlock()
		if s.metrics != nil {
			s.metrics.AuditDropped()
		}
		now := time.Now().UnixNano()
		last := s.lastQueueWarning.Load()
		if now-last >= int64(time.Second) && s.lastQueueWarning.CompareAndSwap(last, now) {
			s.logger.Warn("audit log queue full", "type", entry.Type)
		}
	}
}

func (s *Service) consume() {
	defer close(s.done)
	ctx := context.Background()
	batch := make([]LogEntry, 0, writeBatchSize)
	timer := time.NewTimer(writeBatchDelay)
	timer.Stop()
	defer timer.Stop()
	var deadline <-chan time.Time
	flush := func() {
		timer.Stop()
		deadline = nil
		switch len(batch) {
		case 0:
		case 1:
			s.writeOne(ctx, batch[0])
		default:
			err := s.repo.CreateBatch(ctx, batch)
			if s.metrics != nil {
				s.metrics.AuditBatchWrite(err)
			}
			if err != nil {
				s.logger.Warn("persist audit batch", "rows", len(batch), "error", err)
				// A rejected statement wrote nothing. Isolate the bad row without
				// replaying a batch whose commit may have succeeded.
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && (strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23")) {
					for _, entry := range batch {
						s.writeOne(ctx, entry)
					}
				}
			}
		}
		clear(batch)
		batch = batch[:0]
	}
	for {
		select {
		case entry, ok := <-s.queue:
			if !ok {
				flush()
				return
			}
			if entry.Type != TypeRequest {
				flush()
				s.writeOne(ctx, entry)
				continue
			}
			if len(batch) == 0 {
				timer.Reset(writeBatchDelay)
				deadline = timer.C
			}
			batch = append(batch, entry)
			if len(batch) == writeBatchSize {
				flush()
			}
		case <-deadline:
			flush()
		}
	}
}

func (s *Service) writeOne(ctx context.Context, entry LogEntry) {
	err := s.repo.Create(ctx, entry)
	if s.metrics != nil {
		s.metrics.AuditWrite(err)
	}
	if err != nil {
		s.logger.Warn("persist audit log", "type", entry.Type, "error", err)
	}
}

// Cleanup removes expired rows in bounded batches for each log type.
func (s *Service) Cleanup(ctx context.Context, now time.Time) error {
	const batchSize = 500
	for _, retention := range []struct {
		logType string
		days    int
	}{
		{TypeOperation, 30},
		{TypeLogin, 180},
		{TypeRequest, 180},
	} {
		cutoff := now.AddDate(0, 0, -retention.days)
		for range 20 {
			removed, err := s.repo.DeleteBefore(ctx, retention.logType, cutoff, batchSize)
			if err != nil {
				return database.DBError(err)
			}
			if removed < batchSize {
				break
			}
		}
	}
	return nil
}
