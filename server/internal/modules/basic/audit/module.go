package audit

import (
	"log/slog"

	"gorm.io/gorm"

	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/observability"
)

// Module shares one audit service between the request queue, REST, MCP and jobs.
type Module struct {
	Service *Service
	Handler *Handler
}

func NewModule(db *gorm.DB, scope *datascope.Resolver, metrics *observability.Metrics, logger *slog.Logger) Module {
	service := NewObservedService(logger, NewGormRepository(db), metrics)
	return Module{Service: service, Handler: NewHandler(service, scope)}
}
