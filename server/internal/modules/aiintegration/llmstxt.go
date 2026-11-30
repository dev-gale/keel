package aiintegration

import (
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"github.com/gin-gonic/gin"
)

type RouteGroup struct {
	Method string
	Path   string
	Group  string
	Label  string
}

const repository = "https://github.com/dev-gale/keel"

func (s Skills) RegisterLLMs(router *gin.Engine, metadata []RouteGroup, logger *slog.Logger) {
	sections := make(map[string]RouteGroup, len(metadata))
	for _, route := range metadata {
		sections[route.Method+" "+route.Path] = route
	}
	router.GET("/llms.txt", func(c *gin.Context) {
		items, err := s.List()
		if err != nil {
			logger.Warn("load skills for llms.txt", "error", err)
		}
		c.Data(http.StatusOK, "text/plain; charset=utf-8", []byte(renderLLMs(router.Routes(), sections, items)))
	})
}

func renderLLMs(routes gin.RoutesInfo, sections map[string]RouteGroup, skills []SkillSummary) string {
	var out strings.Builder
	out.WriteString(`# Keel

> 开源中后台管理系统，使用 Go、Gin 和 Umi Max，提供 API、Agent Skills 与 MCP 只读工具供 AI Agent 使用。

## 文档
- [项目仓库](` + repository + `)
- [部署注意事项](` + repository + `/blob/main/docs/deployment-notes.md)
- [接口延迟基线](` + repository + `/blob/main/docs/latency-baseline.md)

## 公开接口
- [健康检查](/health/ready) — PostgreSQL 和 Redis 就绪状态
- [llms.txt](/llms.txt) — 项目自描述索引

## 鉴权接口
使用 POST /api/v1/auth/login 获取 Access Token。业务接口要求 Authorization: Bearer <access_token>，并按 Casbin 授权。
/api/v1 使用 payload v1。先 POST /api/v1/auth/payload-key 建立加密通道，再按部署文档发送请求和解密响应。
- [Agent Skills](/api/v1/skills) — 查询操作技能清单与正文
- [MCP Server](/mcp) — POST，Streamable HTTP 单 JSON 响应，Bearer 鉴权，工具按对应 API 授权，使用普通 JSON

## 核心接口（/api/v1）
`)
	groups := make(map[string][]string)
	for _, route := range routes {
		if !strings.HasPrefix(route.Path, "/api/v1/") || strings.HasPrefix(route.Path, "/api/v1/auth/") {
			continue
		}
		label := route.Method + " " + route.Path
		group := "其他"
		if entry, ok := sections[label]; ok {
			group = entry.Group
			label += " — " + entry.Label
		}
		groups[group] = append(groups[group], label)
	}
	names := make([]string, 0, len(groups))
	for group := range groups {
		names = append(names, group)
	}
	sort.Strings(names)
	for _, group := range names {
		fmt.Fprintf(&out, "\n### %s\n", group)
		sort.Strings(groups[group])
		for _, route := range groups[group] {
			fmt.Fprintf(&out, "- %s\n", route)
		}
	}
	out.WriteString("\n## 操作技能（Skills）\n")
	for _, skill := range skills {
		fmt.Fprintf(&out, "- [%s](/api/v1/skills/%s) — %s\n", skill.Name, skill.Name, strings.Join(strings.Fields(skill.Description), " "))
	}
	return out.String()
}
