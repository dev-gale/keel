---
name: keel-ops
description: 维护 Keel 的健康检查、运维端口与就绪探测时使用，定位 server/internal/app/health.go 并检查跨模块影响。
---

# 健康检查、运维端口与就绪探测

## 入口和契约

打开 `server/internal/app/health.go`。registerHealth 在根路由挂 GET /health/live 与 /health/ready。readiness 在两秒上下文内先检查 PostgreSQL 再 Redis；不可用返回 503，首项失败时后者未必有字段。

## 修改步骤

在 ops.go 区分 newMetricsHandler、newPProfHandler 与 API 监听，核对 opsAuthorized、回环地址和配置的生产限制。变动就绪结构时同步检查 MCP 的 Readiness、部署 healthcheck 和告警规则。

## 最小验证

仓库根运行 `cd server && go test ./internal/app ./internal/config`。覆盖依赖分别失败、恢复与受保护端点访问控制，不向日志写入运维令牌。

按需阅读：[observability](../keel-observability/SKILL.md)、[config](../keel-config/SKILL.md)、[mcp](../keel-mcp/SKILL.md)。
