package dictionary

import (
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/platform/outbox"
	"keel/server/internal/platform/uow"
)

// Module shares one dictionary service between REST, MCP and outbox delivery.
type Module struct {
	Service *Service
	Handler *Handler
}

func NewModule(db *gorm.DB, redisClient *redis.Client, metrics InvalidationMetrics, events *outbox.Repository) Module {
	service := NewService(NewGormTypeRepository(db), NewGormItemRepository(db), NewRedisCache(redisClient, metrics), uow.New(db), events)
	return Module{Service: service, Handler: NewHandler(service)}
}

func (m Module) OutboxHandlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{outbox.DictInvalidate: m.Service.HandleInvalidate}
}
