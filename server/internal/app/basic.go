package app

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/modules/basic/audit"
	"keel/server/internal/modules/basic/dictionary"
	"keel/server/internal/modules/basic/file"
	"keel/server/internal/modules/basic/job"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/outbox"
)

type basicModules struct {
	audit      audit.Module
	dictionary dictionary.Module
	file       file.Module
	job        job.Module
}

func newBasic(cfg *Config, db *gorm.DB, redisClient *redis.Client, scope *datascope.Resolver,
	events *outbox.Repository, metrics *observability.Metrics, logger *slog.Logger,
) (basicModules, error) {
	auditModule := audit.NewModule(db, scope, metrics, logger)
	dictModule := dictionary.NewModule(db, redisClient, metrics, events)
	fileModule, err := file.NewModule(db, redisClient, scope, cfg.Storage, cfg.Scanning, metricsAdapter{metrics}, logger)
	if err != nil {
		auditModule.Service.Close()
		return basicModules{}, err
	}
	jobModule, err := job.NewModule(db, redisClient, scope, cfg.Jobs, metricsAdapter{metrics}, logger, auditModule.Builtins(), fileModule.Builtins())
	if err != nil {
		auditModule.Service.Close()
		return basicModules{}, err
	}
	return basicModules{audit: auditModule, dictionary: dictModule, file: fileModule, job: jobModule}, nil
}

func (b basicModules) registerRoutes(api, protected *gin.RouterGroup) {
	b.dictionary.Handler.RegisterRoutes(protected)
	b.file.Handler.RegisterRoutes(api, protected)
	b.job.Handler.RegisterRoutes(protected)
	b.audit.Handler.RegisterRoutes(protected)
}

func (b basicModules) outboxHandlers() []map[string]outbox.Handler {
	return []map[string]outbox.Handler{b.dictionary.OutboxHandlers()}
}
