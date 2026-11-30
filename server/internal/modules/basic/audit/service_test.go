package audit

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

type auditWriteRecorder struct {
	Repository
	writes chan []LogEntry
}

func (r *auditWriteRecorder) Create(_ context.Context, entry LogEntry) error {
	r.writes <- []LogEntry{entry}
	return nil
}

func (r *auditWriteRecorder) CreateBatch(_ context.Context, entries []LogEntry) error {
	r.writes <- append([]LogEntry(nil), entries...)
	return nil
}

func TestAuditBatchFlush(t *testing.T) {
	repo := &auditWriteRecorder{writes: make(chan []LogEntry, writeBatchSize+10)}
	service := NewService(slog.Default(), repo)
	t.Cleanup(service.Close)
	await := func(want int, typ string) {
		t.Helper()
		select {
		case entries := <-repo.writes:
			if len(entries) != want || entries[0].Type != typ {
				t.Fatalf("unexpected write of %d %s entries, want %d %s", len(entries), entries[0].Type, want, typ)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("audit write timed out")
		}
	}
	for range writeBatchSize {
		service.enqueue(LogEntry{Type: TypeRequest})
	}
	await(writeBatchSize, TypeRequest)
	service.enqueue(LogEntry{Type: TypeRequest})
	await(1, TypeRequest)
	service.enqueue(LogEntry{Type: TypeRequest})
	service.enqueue(LogEntry{Type: TypeOperation})
	await(1, TypeRequest)
	await(1, TypeOperation)
	service.enqueue(LogEntry{Type: TypeRequest})
	service.Close()
	await(1, TypeRequest)
}
