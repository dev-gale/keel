---
name: keel-middleware
description: 修改或排查 Keel 的HTTP 中间件与请求上下文时使用，定位 RequestLogger 及关联测试。
---

# HTTP 中间件与请求上下文

从仓库根定位 `server/internal/platform/middleware/middleware.go`，先查 `RequestLogger`。只核实本次变更涉及的分支。

## 调用链与边界

从 server/internal/app/router.go 的 buildRouter 看顺序：请求标识、追踪、日志、审计、恢复与 CORS，随后进入 API 分组。wrapRouter 还涉及 CanonicalDownloadPath 与 HTTP 指标。

## 修改要点

新增中间件前划清健康检查、公开 AI、账户、业务接口的覆盖范围。Gin 注册时固化链；用 shared/contextx 传递标识和主体。拒绝后终止，避免记录完整 URL、凭据或重复写响应。

## 验证

从仓库根运行 `cd server && go test ./internal/app`。覆盖预检、异常、未授权、404、下载路径及 request_id；确认审计和指标无重复。

相关：[audit](../keel-audit/SKILL.md)、[payload](../keel-payload/SKILL.md)、[observability](../keel-observability/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
