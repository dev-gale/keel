package job

import (
	"log/slog"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/config"
	"keel/server/internal/platform/datascope"
)

// Module shares one scheduler between startup and the job use cases.
type Module struct {
	Scheduler *Scheduler
	Handler   *Handler
}

func NewModule(db *gorm.DB, redisClient *redis.Client, scope *datascope.Resolver, cfg config.JobsConfig,
	metrics Metrics, logger *slog.Logger, builtins ...[]Builtin,
) (Module, error) {
	repo := NewGormRepository(db)
	scheduler := NewScheduler(repo, NewRedisLocker(redisClient), metrics, cfg, logger)
	if err := registerBuiltins(scheduler, append(builtins, builtinJobs(repo, logger))...); err != nil {
		return Module{}, err
	}
	return Module{Scheduler: scheduler, Handler: NewHandler(NewService(repo, scheduler), scope)}, nil
}
