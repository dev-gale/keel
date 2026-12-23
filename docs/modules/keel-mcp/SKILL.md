---
name: keel-mcp
description: 修改 Keel 的 HTTP MCP 服务、JSON-RPC 协议、工具参数与授权，或同步 MCP 连接示例时使用。
---
# 维护 Keel MCP 服务

区分服务端 `POST /mcp` 与 `frontend/config/routes.ai.ts` 的 `/ai/mcp`。后者是受保护的说明页，不负责代理调用，也不是编排插件的入口。

## 协议和权限
- `server/internal/app/aiintegration.go` 的 `registerAI` 注入依赖和认证处理器；`server/internal/modules/aiintegration/mcp.go` 的 `MCP.Register` 先检查来源，再对 `POST` 执行 `requireAuth`。来源通过后 `GET` 返回 `405`。
- 客户端携带 Bearer 令牌并发送 `application/json`。`MCP.Handle` 支持 `2025-06-18` 和兼容版本 `2025-03-26`，通知与带 `id` 的请求分开处理。
- `server/internal/modules/aiintegration/tools.go` 的 `callTool` 对非空权限路径按 `GET` 授权。`get_system_status` 无额外路径检查，但仍需入口认证。
- `tools/list` 能列出工具不等于允许调用；`list_users`、`query_logs` 还要保留当前用户身份和相应数据范围。

## 变更步骤
1. 在 `NewMCP` 中通过 `makeTool` 绑定名称、说明、权限路径、参数模式和处理函数；核对必填字段与 Go 输入校验一致。
2. 复用 `ToolServices` 中的业务服务。区分协议错误、参数错误和授权失败，不能只用 HTTP 状态判断调用成功。
3. 在 `frontend/src/pages/ai/mcp/index.tsx` 的 `MCPServer` 同步 `tools`、`protocolVersion` 和示例，令牌仅用占位符。
4. 核对 `initialize`、`notifications/initialized`、`tools/list`、`tools/call` 顺序，检查通知的 `202` 与正常响应的请求编号。

## 最小验证
执行 `go -C server test ./internal/modules/aiintegration -run '^TestMCPJSONRPC$'`。
示例有变更时执行 `npm --prefix frontend run typecheck`，并对照注册表逐项检查工具参数。

关联技能：[keel-skills](../keel-skills/SKILL.md)、[keel-llms](../keel-llms/SKILL.md)。
