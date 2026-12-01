package aiintegration

import "github.com/gin-gonic/gin"

// Module shares the skills catalog between REST and MCP.
type Module struct {
	skills Skills
	mcp    *MCP
}

func NewModule(services ToolServices, origins []string) Module {
	return Module{skills: services.Skills, mcp: NewMCP(services, origins)}
}

func (m Module) RegisterRoutes(router *gin.Engine, protected *gin.RouterGroup, requireAuth gin.HandlerFunc) {
	m.skills.RegisterRoutes(protected)
	m.mcp.Register(router, requireAuth)
}
