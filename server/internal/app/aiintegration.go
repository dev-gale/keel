package app

import (
	"context"
	"database/sql"
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"keel/server/internal/modules/aiintegration"
	model "keel/server/internal/persistence"
)

func skillsDirectory() string {
	if path := os.Getenv("KEEL_SKILLS_DIR"); path != "" {
		return path
	}
	if info, err := os.Stat("../skills"); err == nil && info.IsDir() {
		if _, err := os.Stat("go.mod"); err == nil {
			return "../skills"
		}
	}
	return "skills"
}

func registerLLMs(router *gin.Engine, db *gorm.DB, skills aiintegration.Skills, logger *slog.Logger) {
	var apis []model.API
	if db != nil {
		if err := db.Where("status = 'enabled' AND deleted_at IS NULL").Find(&apis).Error; err != nil {
			logger.Warn("load API registry for llms.txt", "error", err)
		}
	}
	routes := make([]aiintegration.RouteGroup, 0, len(apis))
	for _, api := range apis {
		routes = append(routes, aiintegration.RouteGroup{Method: api.Method, Path: api.Path, Group: api.GroupName, Label: api.Name})
	}
	skills.RegisterLLMs(router, routes, logger)
}

func registerPublicAI(router *gin.Engine, db *gorm.DB, logger *slog.Logger) aiintegration.Skills {
	skills := aiintegration.NewSkills(skillsDirectory())
	registerLLMs(router, db, skills, logger)
	return skills
}

func registerAI(router *gin.Engine, protected *gin.RouterGroup, services aiintegration.ToolServices,
	db *sql.DB, redisClient *redis.Client, origins []string, requireAuth gin.HandlerFunc,
) {
	services.Readiness = func(ctx context.Context) any { return readiness(ctx, db, redisClient) }
	aiintegration.NewModule(services, origins).RegisterRoutes(router, protected, requireAuth)
}
