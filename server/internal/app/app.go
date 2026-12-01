package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	goredis "github.com/redis/go-redis/v9"

	"keel/server/internal/config"
	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/authz"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/outbox"
	"keel/server/internal/platform/redis"
)

type Config = config.Config

func Run(ctx context.Context, configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	production := cfg.App.Env == "production"
	level := slog.LevelInfo
	if !production {
		level = slog.LevelDebug
	}
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)
	if production {
		gin.SetMode(gin.ReleaseMode)
	}

	db, err := database.Open(cfg.Database, production)
	if err != nil {
		return err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	redisClient, err := redis.Open(ctx, cfg.Redis)
	if err != nil {
		return err
	}
	defer redisClient.Close()

	metrics := observability.NewMetrics()
	metrics.RegisterDBStats(sqlDB.Stats)
	redisClient.AddHook(redis.NewMetricsHook(metrics))
	traceShutdown, err := observability.SetupTracing(ctx, observability.TraceOptions{
		Enabled: cfg.Observability.OTelEnabled, Endpoint: cfg.Observability.OTelEndpoint,
		Insecure: cfg.Observability.OTelInsecure, SampleRate: cfg.Observability.OTelSampleRate,
		Timeout: cfg.Observability.OTelTimeout.Duration, ServiceName: cfg.App.Name, Environment: cfg.App.Env,
	})
	if err != nil {
		return fmt.Errorf("setup tracing: %w", err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = traceShutdown(shutdownCtx)
	}()

	authModule, err := auth.NewModule(ctx, db, redisClient, cfg.Auth, cfg.App.CORSOrigins, metrics, logger)
	if err != nil {
		return err
	}
	authzService := authz.NewService(db, redisClient, logger, metrics)
	scopeResolver := datascope.NewResolver(db)
	outboxRepo := outbox.NewRepository(db)
	basic, err := newBasic(cfg, db, redisClient, scopeResolver, outboxRepo, metrics, logger)
	if err != nil {
		return err
	}
	defer basic.audit.Service.Close()
	outboxGroups := append([]map[string]outbox.Handler{authModule.OutboxHandlers(), authzService.OutboxHandlers()}, basic.outboxHandlers()...)
	outboxWorker, err := newOutboxWorker(outboxRepo, outbox.WorkerOptions{Metrics: metrics, Logger: logger}, outboxGroups...)
	if err != nil {
		return err
	}

	if err := seed(ctx, db, cfg, logger); err != nil {
		return fmt.Errorf("seed data: %w", err)
	}
	if err := authzService.Start(ctx); err != nil {
		return fmt.Errorf("start authorization: %w", err)
	}
	if err := basic.job.Scheduler.Start(ctx); err != nil {
		return fmt.Errorf("start job scheduler: %w", err)
	}

	router, err := buildRouter(cfg, db, sqlDB, redisClient, logger, metrics, authModule, authzService, scopeResolver, basic)
	if err != nil {
		return err
	}
	if err := verifyRouteRegistry(router, db, logger); err != nil {
		return err
	}

	server := &http.Server{
		Addr:              cfg.App.HTTPAddr,
		Handler:           wrapRouter(router, metrics),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	var metricsServer *http.Server
	if cfg.Observability.MetricsEnabled && cfg.Observability.MetricsAddr != "" {
		metricsServer = newOpsServer(cfg.Observability.MetricsAddr, cfg.Observability.Ops.AuthToken, newMetricsHandler(metrics))
		startOpsServer(metricsServer, "metrics", logger)
	}

	var pprofServer *http.Server
	if cfg.Observability.PProfEnabled && cfg.Observability.PProfAddr != "" {
		pprofServer = newOpsServer(cfg.Observability.PProfAddr, cfg.Observability.Ops.AuthToken, newPProfHandler())
		startOpsServer(pprofServer, "pprof", logger)
	}

	runCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	go probeDependencies(runCtx, sqlDB, redisClient, metrics)
	outboxWorker.Start(runCtx)
	go authModule.MaintainSessions(runCtx, outboxRepo, metrics, logger)

	serverErr := make(chan error, 1)
	go func() {
		logger.Info("api listening", "addr", cfg.App.HTTPAddr, "env", cfg.App.Env)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case <-runCtx.Done():
		logger.Info("shutdown signal received")
	case err := <-serverErr:
		logger.Error("api server failed", "error", err)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.App.ShutdownTimeout.Duration)
	defer cancel()
	if metricsServer != nil {
		_ = metricsServer.Shutdown(shutdownCtx)
	}
	if pprofServer != nil {
		_ = pprofServer.Shutdown(shutdownCtx)
	}
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server shutdown", "error", err)
	}
	_ = basic.job.Scheduler.Stop(shutdownCtx)
	logger.Info("shutdown complete")
	if len(serverErr) > 0 {
		return <-serverErr
	}
	return nil
}

func probeDependencies(ctx context.Context, sqlDB *sql.DB, redisClient *goredis.Client, metrics *observability.Metrics) {
	probe := func() {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		metrics.SetDependencyHealth("postgres", sqlDB.PingContext(pingCtx) == nil)
		metrics.SetDependencyHealth("redis", redisClient.Ping(pingCtx).Err() == nil)
	}
	probe()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			probe()
		}
	}
}
