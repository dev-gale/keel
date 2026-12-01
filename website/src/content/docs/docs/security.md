---
title: 安全策略
description: 漏洞报告渠道、响应时限、支持范围与部署安全基线
---

本页说明 Keel 的漏洞报告流程与部署时需要守住的安全底线。

## 报告漏洞

**不要**通过公开 Issue 报告安全漏洞。请使用以下任一私有渠道：

1. GitHub 仓库的「Private vulnerability reporting」（推荐，带完整时间线）；
2. 项目维护者的邮件地址（见仓库主页联系方式）。

报告时请尽量包含：受影响的版本或 commit、复现步骤、影响面判断（能否越权、能否读取他人数据、是否需要已认证），以及你建议的缓解方式。

## 响应流程

| 阶段 | 承诺 |
| --- | --- |
| 确认收到 | 72 小时内 |
| 影响评估 | 与报告人同步确认严重程度与受影响版本 |
| 修复与发布 | 在 `main` 上修复并按补丁版本发布 |
| 公开致谢 | 修复发布后公开致谢，署名与否由报告人决定 |

在修复发布前，请不要公开细节或在第三方渠道传播。

## 支持范围

| 版本 | 状态 |
| --- | --- |
| `latest`（`main`） | 修复中 |
| 更早版本 | 不提供安全修复 |

安全修复默认落在 `main`，需要回灌的版本按 [发布与分支](/keel/docs/release-workflow/) 的 hotfix 流程处理。

## 报告范围

以下属于有价值的安全报告：

- **认证与会话**：绕过登录、令牌重放、刷新令牌轮换失效、会话撤销不生效（`security_version` 机制失效）；
- **授权**：角色 → 菜单 → API 三级授权绕过，跨组织越权读写、文件所有权绕过、数据范围（`data_scope`）逃逸；
- **payload 加密**：`X-Payload` 的 AAD 绑定可被绕过、`sequence` 重放检测失效、密钥派生问题；
- **注入**：SQL 注入、迁移脚本注入、路径穿越（含 `skills` 目录读取）；
- **MFA**：TOTP 重放、恢复码复用、挑战令牌篡改；
- **文件与扫描**：上传绕过扫描、下载票据越权、对象键穿越；
- **运维端点**：`/metrics`、`/debug/pprof` 未授权访问。

以下一般不算漏洞，但欢迎讨论：缺少速率限制导致的资源消耗、需要已获得超级管理员权限才能触发的行为、仅在关闭 TLS 的本地环境出现的问题。

## 部署安全基线

### 密钥管理

`configs/` 中的口令与密钥字段一律为空占位，**必须**通过环境变量注入：

```bash
export AUTH_HASH_SECRET="$(openssl rand -hex 32)"
export MFA_ENCRYPTION_KEY="$(openssl rand -hex 32)"
export ADMIN_PASSWORD='your-secret-here'
export OPS_AUTH_TOKEN="$(openssl rand -hex 24)"
```

- `AUTH_HASH_SECRET`、`MFA_ENCRYPTION_KEY` 均需 ≥32 字符；
- `OPS_AUTH_TOKEN` 需 ≥16 字符；
- 生产环境校验会拒绝含 `CHANGE` 或 `local-only` 的示例值。

### 传输层

生产必须启用 TLS。应用层加密（payload v1，ECDH-P256 + AES-256-GCM）是**纵深防御**，不替代 TLS：它保护的是内部链路上的明文与日志泄漏，不解决证书信任与中间人问题。

### 运维端点

`/metrics` 与 `/debug/pprof` 由独立的 ops server 提供，默认只监听 `127.0.0.1`：

- 配置了 `OPS_AUTH_TOKEN` 时必须携带 `Authorization: Bearer <token>`（SHA-256 后常量时间比较）；
- 未配置 token 时仅放行回环来源；
- 非回环监听必须配 token，否则启动失败；
- 生产环境保持 `pprof_enabled=false`，除非显式允许。

### 部署到反向代理后

- `TRUSTED_PROXIES` 必须写明代理地址，否则 `c.ClientIP()` 取到的是代理 IP，登录限流会把所有用户算成同一个来源；
- `CORS_ALLOWED_ORIGINS` 必须写完整 origin（协议 + 主机 + 端口），生产禁止 `*`；
- `AUTH_COOKIE_SECURE=true`，`AUTH_COOKIE_SAME_SITE` 在跨站场景用 `none`（此时必须同时 `secure`）。

### 多实例部署

payload 通道保存在**发起握手的实例内存**中，负载均衡必须按 `key_id`（或客户端会话）粘滞，握手后 5 分钟内不可漂移。否则会出现间歇性 `428`。

### AI 与自动化账号

为自动化与 AI 访问创建独立低权限角色，不要复用超级管理员令牌。MCP 的每个工具都按工具对应的 API 权限校验（`list_users` 对应 `GET /api/v1/users`，`query_logs` 对应 `GET /api/v1/logs`，`get_skill` 对应 `GET /api/v1/skills/:name`），角色没授权就无法调用。

### 审计

`sys_logs` 单表承载操作、登录、请求三类日志，含 `result`、`status_code`、`latency_ms`、`reason_code` 等审计字段。保留期为操作 30 天、登录 180 天、请求 180 天，由 `cleanup_logs` 任务批量物理删除。若合规要求更长保留期，需要在外部归档后再清理。

## 加固检查清单

- [ ] `AUTH_HASH_SECRET` 与 `MFA_ENCRYPTION_KEY` 为独立随机值，未使用示例值
- [ ] 生产 `AUTH_COOKIE_SECURE=true`，`MFA_REQUIRE_SUPER=true`
- [ ] `SCANNER_ENABLED=true` 且 `SCANNER_ENGINE=clamav`
- [ ] `OPS_AUTH_TOKEN` 已配置，metrics/pprof 不暴露到公网
- [ ] TLS 终止在入口，`TRUSTED_PROXIES` 与 `CORS_ALLOWED_ORIGINS` 与实际拓扑一致
- [ ] AI/自动化使用专用低权限角色
- [ ] 备份包含 `.sha256` 与 `.meta.json`，且已通过隔离库恢复校验

相关页面：[配置项参考](/keel/docs/configuration/)、[发布与分支](/keel/docs/release-workflow/)。
