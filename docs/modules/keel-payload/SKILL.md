---
name: keel-payload
description: 修改或排查 Keel 的应用层传输协议与兼容性时使用，定位 Middleware 及关联测试。
---

# 应用层传输协议与兼容性

从仓库根定位 `server/internal/platform/payload/middleware.go`，先查 `Middleware`。只核实本次变更涉及的分支。

## 调用链与边界

在 server/internal/app/router.go 核对握手与 API 分组顺序；keys.go 管理通道，writer.go 包装响应。浏览器配对入口是 frontend/src/services/request.ts 的 createPayloadTransport。

## 修改要点

沿用既有协议和安全库。同步检查请求方法、路径及查询串、上传边界、空响应和错误响应契约。保持默认加密及非开发环境强制保护，不用网络错误触发降级，不替代 TLS 和鉴权。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/payload`。另在 frontend 运行 node --test tests/e2e/payload.test.cjs，核对并发、续期、上传、异常响应与原有互操作性。

相关：[middleware](../keel-middleware/SKILL.md)、[config](../keel-config/SKILL.md)、[auth](../keel-auth/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
