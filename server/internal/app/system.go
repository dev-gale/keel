package app

import (
	"log/slog"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	systemapi "keel/server/internal/modules/system/api"
	"keel/server/internal/modules/system/menu"
	"keel/server/internal/modules/system/org"
	"keel/server/internal/modules/system/position"
	"keel/server/internal/modules/system/role"
	"keel/server/internal/modules/system/user"
	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/authz"
	"keel/server/internal/platform/datascope"
)

// registerSystem mounts the system domain and returns the user service shared with MCP.
func registerSystem(protected *gin.RouterGroup, db *gorm.DB, scope *datascope.Resolver,
	authService *auth.Service, authzService *authz.Service, passwordMinLength int, logger *slog.Logger,
) *user.Service {
	policy := policyReloaderAdapter{authzService}
	sessions := sessionRevokerAdapter{authService}
	passwords := passwordAdapter{passwordMinLength}

	systemapi.NewModule(db, scope, policy).RegisterRoutes(protected)
	menu.NewModule(db, scope, policy).RegisterRoutes(protected)
	org.NewModule(db, scope).RegisterRoutes(protected)
	position.NewModule(db, scope).RegisterRoutes(protected)
	role.NewModule(db, scope, sessions, policy, logger).RegisterRoutes(protected)
	users := user.NewModule(db, scope, sessions, policy, passwords, mfaResetterAdapter{authService}, logger)
	users.Handler.RegisterRoutes(protected)
	return users.Service
}
