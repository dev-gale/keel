package audit

import (
	"context"
	"time"

	"keel/server/internal/modules/basic/job"
)

func (m Module) Builtins() []job.Builtin {
	return []job.Builtin{{Key: "cleanup_logs", Run: func(ctx context.Context, _ map[string]any) error {
		return m.Service.Cleanup(ctx, time.Now())
	}}}
}
