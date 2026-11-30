package app

import (
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"

	"keel/server/internal/modules/aiintegration"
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

func registerLLMs(router *gin.Engine, skills aiintegration.Skills, logger *slog.Logger) {
	routes := make([]aiintegration.RouteGroup, 0, len(apiSeeds))
	for _, spec := range apiSeeds {
		routes = append(routes, aiintegration.RouteGroup{Method: spec.Method, Path: spec.Path, Group: spec.GroupName, Label: spec.Name})
	}
	skills.RegisterLLMs(router, routes, logger)
}
