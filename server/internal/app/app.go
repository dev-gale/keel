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
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	goredis "github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/config"
	"keel/server/internal/modules/aiintegration"
	auditmodule "keel/server/internal/modules/basic/audit"
	dictionarymodule "keel/server/internal/modules/basic/dictionary"
	filemodule "keel/server/internal/modules/basic/file"
	filescanner "keel/server/internal/modules/basic/file/scanner"
	"keel/server/internal/modules/basic/file/storage"
	jobmodule "keel/server/internal/modules/basic/job"
	systemapi "keel/server/internal/modules/system/api"
	"keel/server/internal/modules/system/menu"
	"keel/server/internal/modules/system/org"
	"keel/server/internal/modules/system/position"
	"keel/server/internal/modules/system/role"
	tenant "keel/server/internal/modules/system/tenant"
	"keel/server/internal/modules/system/user"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/authz"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/middleware"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/outbox"
	"keel/server/internal/platform/payload"
	"keel/server/internal/platform/redis"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/response"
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

	db, tenantManager, err := database.OpenTenantAware(cfg.Database, production)
	if err != nil {
		return err
	}
	sqlDB := tenantManager.ControlSQL()
	if sqlDB == nil {
		sqlDB, _ = db.DB()
	}
	if sqlDB != nil {
		defer sqlDB.Close()
	}
	defer tenantManager.Close()
	if err := database.Migrate(cfg.Database.DSN); err != nil {
		return err
	}
	redisClient, err := redis.Open(ctx, cfg.Redis)
	if err != nil {
		return err
	}
	defer redisClient.Close()

	metrics := observability.NewMetrics()
	metrics.RegisterDBStats(sqlDB.Stats, tenantManager.Stats)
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

	authService, err := auth.NewService(db, redisClient, cfg.Auth, cfg.Features, metrics, logger)
	if err != nil {
		return err
	}
	oidcService, err := auth.NewOIDCService(ctx, db, redisClient, cfg.Auth.OIDC, authService, logger)
	if err != nil {
		return fmt.Errorf("initialize OIDC: %w", err)
	}
	authzService := authz.NewService(db, redisClient, logger, metrics)
	scopeResolver := datascope.NewResolver(db)
	auditService := auditmodule.NewObservedService(logger, auditmodule.NewGormRepository(db), metrics)
	defer auditService.Close()
	auditHandler := auditmodule.NewHandler(auditService, scopeResolver)
	outboxRepo := outbox.NewRepository(db)
	dictService := dictionarymodule.NewService(
		dictionarymodule.NewGormTypeRepository(db),
		dictionarymodule.NewGormItemRepository(db),
		dictionarymodule.NewRedisCache(redisClient, metrics),
		uow.New(db), outboxRepo,
	)
	dictHandler := dictionarymodule.NewHandler(dictService)
	storageManager, err := storage.NewManager(cfg.Storage)
	if err != nil {
		return err
	}
	fileScanner, err := filescanner.New(cfg.Scanning)
	if err != nil {
		return fmt.Errorf("create file scanner: %w", err)
	}
	fileService := filemodule.NewService(
		filemodule.NewGormRepository(db),
		filemodule.NewStorageAdapter(storageManager),
		filemodule.NewScannerAdapter(fileScanner),
		metricsAdapter{metrics},
		logger,
		filemodule.Config{
			MaxUploadMB: int(cfg.Storage.MaxUploadMB), ScanEnabled: cfg.Scanning.Enabled,
			InlineScan: cfg.Scanning.InlineScan, ScanTimeout: cfg.Scanning.Timeout.Duration,
			ScanBatch: cfg.Scanning.BatchSize, MaxAttempts: cfg.Scanning.MaxAttempts,
		},
	)
	fileHandler := filemodule.NewHandler(fileService, scopeResolver, redisClient, int(cfg.Storage.MaxUploadMB))
	jobRepo := jobmodule.NewGormRepository(db)
	jobScheduler := jobmodule.NewScheduler(jobRepo, jobmodule.NewRedisLocker(redisClient), metricsAdapter{metrics}, cfg.Jobs, logger)
	jobService := jobmodule.NewService(jobRepo, jobScheduler)
	registerJobs(jobScheduler, db, auditService, fileService, logger)

	if err := seed(ctx, db, cfg, logger); err != nil {
		return fmt.Errorf("seed data: %w", err)
	}
	if err := authzService.Start(ctx); err != nil {
		return fmt.Errorf("start authorization: %w", err)
	}
	if err := jobScheduler.Start(ctx); err != nil {
		return fmt.Errorf("start job scheduler: %w", err)
	}

	router := gin.New()
	if err := router.SetTrustedProxies(cfg.App.TrustedProxies); err != nil {
		return fmt.Errorf("configure trusted proxies: %w", err)
	}
	router.Use(observability.HandlerRoute, middleware.RequestID())
	router.Use(observability.TraceMiddleware(cfg.App.Name))
	router.Use(middleware.RequestLogger(logger, metrics, nil))
	router.Use(auditService.Middleware())
	router.Use(middleware.Recovery(logger))
	router.Use(middleware.CORS(cfg.App.CORSOrigins))

	registerHealth(router, sqlDB, redisClient)
	skills := aiintegration.NewSkills(skillsDirectory())
	registerLLMs(router, db, skills, logger)

	api := router.Group("/api/v1")
	api.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	})
	payloadTransport := payload.New(logger)
	api.POST("/auth/payload-key", payloadTransport.Handshake)
	api.Use(payloadTransport.Middleware((cfg.Storage.MaxUploadMB + 1) << 20))
	authHandler := auth.NewHandler(authService, cfg.Auth, cfg.App.CORSOrigins, oidcService)
	authGroup := api.Group("/auth")
	authGroup.POST("/login", authHandler.Login)
	authGroup.POST("/refresh", authHandler.Refresh)
	authGroup.GET("/captcha", authHandler.Captcha)
	authGroup.GET("/mfa/challenge", authHandler.MFAChallengeInfo)
	authGroup.POST("/mfa/setup", authHandler.MFASetup)
	authGroup.POST("/mfa/confirm", authHandler.MFAConfirm)
	authGroup.POST("/mfa/enroll/setup", authHandler.MFASetup)
	authGroup.POST("/mfa/enroll/confirm", authHandler.MFAConfirm)
	authGroup.POST("/mfa/verify", authHandler.MFAVerify)
	authGroup.POST("/mfa/recovery", authHandler.MFARecovery)
	authGroup.GET("/oidc/providers", authHandler.OIDCProviders)
	authGroup.GET("/oidc/:provider/login", authHandler.OIDCLogin)
	authGroup.GET("/oidc/:provider/callback", authHandler.OIDCCallback)

	authProtected := authGroup.Group("")
	authProtected.Use(auth.RequireAuth(authService))
	authProtected.GET("/me", authHandler.Me)
	authProtected.POST("/logout", authHandler.Logout)
	authProtected.GET("/sessions", authHandler.Sessions)
	authProtected.DELETE("/sessions/:id", authHandler.RevokeSession)
	authProtected.PUT("/password", authHandler.ChangePassword)
	authProtected.GET("/security", authHandler.MFASecurity)
	authProtected.POST("/switch-tenant", authHandler.SwitchTenant)
	authProtected.DELETE("/oidc/:provider/link", authHandler.UnlinkIdentity)
	authProtected.POST("/account/mfa/setup", authHandler.AccountMFASetup)
	authProtected.POST("/account/mfa/confirm", authHandler.AccountMFAConfirm)
	authProtected.DELETE("/account/mfa", authHandler.AccountMFADisable)
	authProtected.POST("/oidc/:provider/link", authHandler.OIDCLink)

	protected := api.Group("")
	protected.Use(auth.RequireAuth(authService), authzService.Middleware())
	apiRepo := systemapi.NewGormRepository(db)
	systemapi.NewHandler(systemapi.NewService(apiRepo, apiRepo, policyReloaderAdapter{authzService}), scopeResolver).RegisterRoutes(protected)
	menuRepo := menu.NewGormRepository(db)
	menu.NewHandler(menu.NewService(menuRepo, menuRepo, policyReloaderAdapter{authzService}), scopeResolver).RegisterRoutes(protected)
	orgRepo := org.NewGormRepository(db)
	org.NewHandler(org.NewService(orgRepo, orgRepo), scopeResolver).RegisterRoutes(protected)
	position.NewHandler(position.NewService(position.NewGormRepository(db)), scopeResolver).RegisterRoutes(protected)
	roleRepo := role.NewGormRepository(db)
	role.NewHandler(role.NewService(roleRepo, roleRepo, sessionRevokerAdapter{authService}, policyReloaderAdapter{authzService}, logger), scopeResolver).RegisterRoutes(protected)
	userRepo := user.NewGormRepository(db)
	userService := user.NewService(userRepo, userRepo, sessionRevokerAdapter{authService}, policyReloaderAdapter{authzService}, passwordAdapter{cfg.Auth.PasswordMinLength}, mfaResetterAdapter{authService}, logger)
	user.NewHandler(userService, scopeResolver).RegisterRoutes(protected)
	tenant.NewHandler(tenant.NewService(
		tenant.NewGormRepository(db),
		policyReloaderAdapter{authzService},
		tenantRevokerAdapter{authService},
		passwordAdapter{cfg.Auth.PasswordMinLength},
		cfg.Features.TenantEnabled,
	), scopeResolver).RegisterRoutes(protected)
	dictHandler.RegisterRoutes(protected)
	fileHandler.RegisterRoutes(api, protected)
	jobHandler := jobmodule.NewHandler(jobService, scopeResolver)
	jobHandler.RegisterRoutes(protected)
	auditHandler.RegisterRoutes(protected)
	skills.RegisterRoutes(protected)
	aiintegration.NewMCP(aiintegration.ToolServices{
		Users: userService, Audit: auditService, Dictionary: dictService, Skills: skills, Scope: scopeResolver,
		Readiness: func(ctx context.Context) any { return readiness(ctx, sqlDB, redisClient) },
		Authorize: authzService.Authorize,
	}, cfg.App.CORSOrigins).Register(router, auth.RequireAuth(authService))

	if err := verifyRouteRegistry(router, db, logger); err != nil {
		return err
	}
	router.NoRoute(func(c *gin.Context) {
		response.Fail(c, apperror.NotFound("route not found"))
	})

	server := &http.Server{
		Addr:              cfg.App.HTTPAddr,
		Handler:           metrics.WrapHTTP(middleware.CanonicalDownloadPath(router)),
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
	outboxWorker := outbox.NewWorker(outboxRepo, map[string]outbox.Handler{
		outbox.SessionPurgeRedis: authService.HandleSessionPurge,
		outbox.AuthzReload:       authzService.HandleReload,
		outbox.DictInvalidate:    dictService.HandleInvalidate,
	}, outbox.WorkerOptions{Metrics: metrics, Logger: logger})
	outboxWorker.Start(database.WithControl(runCtx))
	go maintainSessions(database.WithControl(runCtx), authService, outboxRepo, metrics, logger)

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
	_ = jobScheduler.Stop(shutdownCtx)
	logger.Info("shutdown complete")
	if len(serverErr) > 0 {
		return <-serverErr
	}
	return nil
}

func maintainSessions(ctx context.Context, authService *auth.Service, repo *outbox.Repository, metrics *observability.Metrics, logger *slog.Logger) {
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
			if err := authService.ReconcileSessions(ctx); err != nil && ctx.Err() == nil {
				logger.Warn("reconcile session token indexes", "error", err)
			}
		}
	}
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

func verifyRouteRegistry(router *gin.Engine, db *gorm.DB, logger *slog.Logger) error {
	var apis []model.API
	if err := db.Where("status = 'enabled' AND deleted_at IS NULL").Find(&apis).Error; err != nil {
		return fmt.Errorf("load API registry: %w", err)
	}
	registered := make(map[string]struct{})
	for _, route := range router.Routes() {
		if strings.HasPrefix(route.Path, "/api/v1/") && !strings.HasPrefix(route.Path, "/api/v1/auth/") {
			registered[route.Method+" "+route.Path] = struct{}{}
		}
	}
	registry := make(map[string]struct{}, len(apis))
	for _, api := range apis {
		key := api.Method + " " + api.Path
		registry[key] = struct{}{}
		if _, ok := registered[key]; !ok {
			logger.Warn("API registry entry has no matching route", "method", api.Method, "path", api.Path)
		}
	}
	for key := range registered {
		if key == "GET /api/v1/files/:id/download" {
			continue // The download ticket carries authorization from the issuance route.
		}
		if _, ok := registry[key]; !ok {
			return fmt.Errorf("protected route %s is not registered in sys_apis", key)
		}
	}
	return nil
}

func registerJobs(scheduler *jobmodule.Scheduler, db *gorm.DB, auditService *auditmodule.Service, fileService *filemodule.Service, logger *slog.Logger) {
	scheduler.RegisterBuiltin("system_heartbeat", func(ctx context.Context, params map[string]any) error {
		logger.Info("scheduled task heartbeat")
		return nil
	})
	scheduler.RegisterBuiltin("cleanup_logs", func(ctx context.Context, params map[string]any) error {
		return auditService.Cleanup(database.WithControl(ctx), time.Now())
	})
	scheduler.RegisterBuiltin("cleanup_files", func(ctx context.Context, params map[string]any) error {
		_, err := fileService.Cleanup(ctx, time.Now().AddDate(0, 0, -30), 200)
		return err
	})
	scheduler.RegisterBuiltin("scan_pending_files", func(ctx context.Context, params map[string]any) error {
		result, err := fileService.ProcessPending(ctx, 0)
		logger.Info("file scan batch finished", "claimed", result.Claimed, "clean", result.Clean, "infected", result.Infected, "failed", result.Failed)
		return err
	})
	scheduler.RegisterBuiltin("cleanup_jobs", func(ctx context.Context, params map[string]any) error {
		cutoff := time.Now().AddDate(0, 0, -90)
		for batch := 0; batch < 20; batch++ {
			result := db.WithContext(ctx).Exec(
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
	})
}
