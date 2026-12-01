package app

import (
	"fmt"

	"keel/server/internal/platform/outbox"
)

func newOutboxWorker(repo *outbox.Repository, opts outbox.WorkerOptions, groups ...map[string]outbox.Handler) (*outbox.Worker, error) {
	handlers := make(map[string]outbox.Handler)
	for _, group := range groups {
		for kind, handler := range group {
			if _, exists := handlers[kind]; exists {
				return nil, fmt.Errorf("duplicate outbox event kind %q", kind)
			}
			handlers[kind] = handler
		}
	}
	return outbox.NewWorker(repo, handlers, opts), nil
}
