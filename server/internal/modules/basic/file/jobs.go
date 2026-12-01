package file

import (
	"context"
	"time"

	"keel/server/internal/modules/basic/job"
)

func (m Module) Builtins() []job.Builtin {
	return []job.Builtin{
		{Key: "cleanup_files", Run: func(ctx context.Context, _ map[string]any) error {
			_, err := m.Service.Cleanup(ctx, time.Now().AddDate(0, 0, -30), 200)
			return err
		}},
		{Key: "scan_pending_files", Run: func(ctx context.Context, _ map[string]any) error {
			result, err := m.Service.ProcessPending(ctx, 0)
			m.Service.logger.Info("file scan batch finished", "claimed", result.Claimed, "clean", result.Clean, "infected", result.Infected, "failed", result.Failed)
			return err
		}},
	}
}
