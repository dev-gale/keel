package auth

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/config"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/outbox"
)

// Module shares one authentication service between account endpoints, OIDC and outbox delivery.
type Module struct {
	Service *Service
	Handler *Handler
}

func NewModule(ctx context.Context, db *gorm.DB, redisClient *redis.Client, cfg config.AuthConfig,
	origins []string, metrics *observability.Metrics, logger *slog.Logger,
) (Module, error) {
	service, err := NewService(db, redisClient, cfg, metrics, logger)
	if err != nil {
		return Module{}, err
	}
	oidc, err := NewOIDCService(ctx, db, redisClient, cfg.OIDC, service, logger)
	if err != nil {
		return Module{}, fmt.Errorf("initialize OIDC: %w", err)
	}
	return Module{Service: service, Handler: NewHandler(service, cfg, origins, oidc)}, nil
}

func (m Module) OutboxHandlers() map[string]outbox.Handler {
	return map[string]outbox.Handler{outbox.SessionPurgeRedis: m.Service.HandleSessionPurge}
}

// MaintainSessions observes pending revocations and reconciles interrupted token updates.
func (m Module) MaintainSessions(ctx context.Context, repo *outbox.Repository, metrics *observability.Metrics, logger *slog.Logger) {
	pending := time.NewTicker(5 * time.Second)
	defer pending.Stop()
	reconcile := time.NewTicker(time.Minute)
	defer reconcile.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-pending.C:
			count, err := repo.Pending(ctx, outbox.SessionPurgeRedis)
			if err == nil {
				metrics.SetSessionRevokePending(count)
			} else if ctx.Err() == nil {
				logger.Warn("count pending session revocations", "error", err)
			}
		case <-reconcile.C:
			if err := m.Service.ReconcileSessions(ctx); err != nil && ctx.Err() == nil {
				logger.Warn("reconcile session token indexes", "error", err)
			}
		}
	}
}
