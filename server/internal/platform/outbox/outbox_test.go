package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type fakeStore struct {
	events []Event
	done   []int64
	fails  []time.Time
}

func (s *fakeStore) Claim(context.Context, int) ([]Event, error) {
	if len(s.events) == 0 {
		return nil, nil
	}
	e := s.events[0]
	s.events = s.events[1:]
	e.Attempts++
	return []Event{e}, nil
}
func (s *fakeStore) MarkDone(_ context.Context, id int64) error {
	s.done = append(s.done, id)
	return nil
}
func (s *fakeStore) MarkFailure(_ context.Context, _ int64, _ error, next time.Time) error {
	s.fails = append(s.fails, next)
	return nil
}

func TestWorkerRetriesFailedEvent(t *testing.T) {
	store := &fakeStore{events: []Event{{ID: 7, TenantID: 1, Kind: AuthzReload, Payload: json.RawMessage(`{}`)}}}
	w := NewWorker(store, map[string]Handler{AuthzReload: func(context.Context, Event) error { return errors.New("temporary") }}, WorkerOptions{Interval: time.Second})
	if err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.fails) != 1 || len(store.done) != 0 {
		t.Fatalf("expected one retry, failures=%d done=%d", len(store.fails), len(store.done))
	}
}

func TestWorkerMarksSuccessfulEventDone(t *testing.T) {
	store := &fakeStore{events: []Event{{ID: 8, TenantID: 1, Kind: DictInvalidate, Payload: json.RawMessage(`{}`)}}}
	w := NewWorker(store, map[string]Handler{DictInvalidate: func(context.Context, Event) error { return nil }}, WorkerOptions{Interval: time.Second})
	if err := w.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(store.done) != 1 || store.done[0] != 8 {
		t.Fatalf("expected event 8 done, got %v", store.done)
	}
}
