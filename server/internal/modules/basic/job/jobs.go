package job

import (
	"context"
	"fmt"
	"log/slog"
	"time"
)

// Builtin is an explicit in-process job contribution from a module.
type Builtin struct {
	Key string
	Run HandlerFunc
}

// registerBuiltins validates the full contribution set before installing it in
// the new scheduler. A duplicate within or across modules is a startup error.
func registerBuiltins(scheduler *Scheduler, groups ...[]Builtin) error {
	seen := make(map[string]struct{})
	for _, group := range groups {
		for _, task := range group {
			if _, exists := seen[task.Key]; exists {
				return fmt.Errorf("duplicate builtin job key %q", task.Key)
			}
			seen[task.Key] = struct{}{}
		}
	}
	for _, group := range groups {
		for _, task := range group {
			scheduler.RegisterBuiltin(task.Key, task.Run)
		}
	}
	return nil
}

func builtinJobs(repo *GormRepository, logger *slog.Logger) []Builtin {
	return []Builtin{
		{Key: "system_heartbeat", Run: func(context.Context, map[string]any) error {
			logger.Info("scheduled task heartbeat")
			return nil
		}},
		{Key: "cleanup_jobs", Run: func(ctx context.Context, _ map[string]any) error {
			return repo.cleanupRuns(ctx, time.Now().AddDate(0, 0, -90))
		}},
	}
}

func (r *GormRepository) cleanupRuns(ctx context.Context, cutoff time.Time) error {
	for range 20 {
		result := r.db.WithContext(ctx).Exec(
			"DELETE FROM sys_job_runs WHERE id IN (SELECT id FROM sys_job_runs WHERE created_at < ? LIMIT 500)", cutoff,
		)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected < 500 {
			break
		}
	}
	return nil
}
