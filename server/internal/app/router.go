package app

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/modules/aiintegration"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/authz"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/middleware"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/payload"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/response"
)

func buildRouter(cfg *Config, db *gorm.DB, sqlDB *sql.DB, redisClient *redis.Client, logger *slog.Logger, metrics *observability.Metrics,
	authModule auth.Module, authzService *authz.Service, scope *datascope.Resolver, basic basicModules,
) (*gin.Engine, error) {
	router := gin.New()
	if err := router.SetTrustedProxies(cfg.App.TrustedProxies); err != nil {
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}
	router.Use(observability.HandlerRoute, middleware.RequestID())
	router.Use(observability.TraceMiddleware(cfg.App.Name))
	router.Use(middleware.RequestLogger(logger, metrics, nil))
	router.Use(basic.audit.Service.Middleware())
	router.Use(middleware.Recovery(logger))
	router.Use(middleware.CORS(cfg.App.CORSOrigins))

	registerHealth(router, sqlDB, redisClient)
	skills := registerPublicAI(router, db, logger)

	api := router.Group("/api/v1")
	api.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	})
	var payloadOpts []payload.Option
	if strings.EqualFold(cfg.App.PayloadEncryption, "disabled") {
		payloadOpts = append(payloadOpts, payload.WithoutEncryption())
	}
	payloadTransport := payload.New(logger, payloadOpts...)
	// Gin snapshots the middleware chain at route/group creation time.
	auth.RegisterPayloadHandshake(api, payloadTransport.Handshake)
	api.Use(payloadTransport.Middleware((cfg.Storage.MaxUploadMB + 1) << 20))
	authModule.Handler.RegisterRoutes(api)

	requireAuth := auth.RequireAuth(authModule.Service)
	protected := api.Group("", requireAuth, authzService.Middleware())
	users := registerSystem(protected, db, scope, authModule.Service, authzService, cfg.Auth.PasswordMinLength, logger)
	basic.registerRoutes(api, protected)
	registerAI(router, protected, aiintegration.ToolServices{
		Users: users, Audit: basic.audit.Service, Dictionary: basic.dictionary.Service, Skills: skills, Scope: scope,
		Authorize: authzService.Authorize,
	}, sqlDB, redisClient, cfg.App.CORSOrigins, requireAuth)

	router.NoRoute(func(c *gin.Context) {
		response.Fail(c, apperror.NotFound("route not found"))
	})
	return router, nil
}

func wrapRouter(router *gin.Engine, metrics *observability.Metrics) http.Handler {
	return metrics.WrapHTTP(middleware.CanonicalDownloadPath(router))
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
