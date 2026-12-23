---
name: keel-observability
description: 修改或排查 Keel 的指标、OpenTelemetry 与链路追踪时使用，定位 SetupTracing 及关联测试。
---

# 指标、OpenTelemetry 与链路追踪

从仓库根定位 `server/internal/platform/observability/observability.go`，先查 `SetupTracing`。只核实本次变更涉及的分支。

## 调用链与边界

HTTP 入口在 http.go 的 WrapHTTP 和 HandlerRoute，数据库池采集在 db.go。应用层在 server/internal/app/app.go 装配，运维端点另见 ops.go。

## 修改要点

按路由模板而非含 ID 的 URL 组织指标；不要用用户名、文件名、令牌作标签。改名称或单位时同步核对 deploy/prometheus-alerts.yml 和 deploy/grafana/。区分外层 HTTP 延迟和业务耗时。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/observability`。核对 TestHandlerMetrics、TestLayerMetricsRegistration、TestSetupTracingDisabledIsNoop，确认一请求只计一次。

相关：[ops](../keel-ops/SKILL.md)、[middleware](../keel-middleware/SKILL.md)、[database](../keel-database/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
