---
title: 更新日志
description: Keel 各版本的功能变更、修复与升级注意事项
---

本页记录各版本的重要变更。格式参考 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循[语义化版本](https://semver.org/lang/zh-CN/)。

## 未发布

暂无变更。

## 0.3.1 — 2026-12-01

### 新增

- 发布文档：分支模型（`main` / `develop` / `release/*`）、版本号规则、公开仓库快照同步与校验清单。
- 迁移 `000015_seed_navigation`：导航数据（73 条 API、51 个菜单节点、71 条菜单-API 关联）改为版本化 SQL，取代启动时的 Go 种子。

### 变更

- Go 启动种子只保留引导数据与 `super_admin` 全量幂等授权（`INSERT ... ON CONFLICT DO NOTHING`），不再创建菜单与 API。
- `/llms.txt` 的接口分组改为从 `sys_apis` 表读取，不再依赖编译期种子。

### 修复

- **顶栏弹出二级菜单不显示图标**：ProLayout `BaseMenu` 的 `hasIcon` 仅对 level 0 生效，导致顶栏下拉子项图标被置空。改为在 `menuItemRender` 内按原生 DOM 结构重建标题节点，仅 horizontal 模式、非一级项生效，不影响侧栏、面包屑与选中态。
- 三个「AI 集成」菜单补齐图标，仅回填空值，不覆盖运维手工配置。
- 原型文档中的占位地址替换为站内相对路径与通用接入形式。

### 升级注意

- 新增迁移 `000015_seed_navigation`，启动时自动执行，幂等可重复运行。
- 迁移账号需可绕过行级安全（迁移文件内已设置 `row_security = off` 与 `app.tenant_id`）。
- **行为变更**：被软删除的种子菜单在重启后不再被重新创建。依赖「重启恢复默认菜单」的部署方式需要调整。
- `000015` 的 down 是 no-op。回退版本号不会删除已插入的导航数据，原因见[数据库迁移](/keel/docs/migrations/)。

### 测试

- 新增 `seed_navigation_integration_test.go`：覆盖全新库、幂等重跑、全量授权、软删不复活、down no-op 五个用例。
- e2e 增加顶栏二级菜单图标断言（弹出层图标 svg ≥ 7）。

## 0.3.0 — 2026-11-30

首个开源版本。

### 新增

- **DDD 四层模块化后端**：handler / service / repository / dto 分层，端口-适配器隔离，业务模块可独立演进。
- **不透明双 Token 认证**：Access Token 仅存内存、Refresh 走 HttpOnly Cookie，含轮换与重放检测，不使用 JWT。
- **Casbin 内存 RBAC**：角色 → 菜单 → API 三级授权，outbox 可靠热更新，每次请求按路由与方法校验。
- **应用层请求响应加密**：ECDH-P256 临时协商 + AES-256-GCM 双向密钥，可选开关，防内部链路明文。
- **统一审计日志**：操作 / 登录 / 请求三类日志单表存储（`sys_logs`），按类型筛选，含 `result`、`status_code`、`latency_ms` 审计字段。
- **安全会话治理**：`security_version` 版本号机制，改密、撤权、禁用租户即时失效旧令牌。
- **AI 集成三件套**：`GET /llms.txt`、`GET /api/v1/skills`、`POST /mcp`（内置只读 MCP Server）。
- **可观测性与运维**：OpenTelemetry + Prometheus 指标、健康检查、备份恢复演练脚本、golang-migrate 版本化迁移。
- **完整功能模块**：用户 / 角色 / 菜单 / API / 组织 / 职位、字典（主从分栏）、文件（本地 / 七牛 / 腾讯 COS + ClamAV 扫描）、定时任务、审计日志。

### 升级注意

- 首个开源版本，无历史版本需要升级。
- 部署前须填写 `AUTH_HASH_SECRET`、`ADMIN_PASSWORD`、`DATABASE_DSN` 中的口令、`REDIS_PASSWORD`。配置项见[配置项参考](/keel/docs/configuration/)。

## 版本兼容性速查

| 版本 | 迁移范围 | 前端版本 | 关键变更 |
| --- | --- | --- | --- |
| `0.3.1` | `000001`–`000015` | `0.3.1` | 导航数据转为 SQL 迁移；软删菜单不复活 |
| `0.3.0` | `000001`–`000014` | `0.3.0` | 首个开源版本；日志三表合一 |

## 升级到 0.3.1 的步骤

```bash
# 1) 备份（含 SHA-256 与元数据）
DATABASE_DSN='postgres://backup@db:5432/keel?sslmode=require' make backup

# 2) 验证备份可恢复
VERIFY_ADMIN_DSN='postgres://admin@db:5432/postgres?sslmode=require' \
  make verify-restore FILE=backups/postgres-YYYYMMDD-HHMMSS.dump

# 3) 拉取代码后只跑迁移，确认无 dirty
make migrate-up

# 4) 重启服务，确认 /health/ready 与登录正常
```

迁移完成后再切流量。若 `schema_migrations.dirty` 为真，服务会拒绝启动，需要先人工定位失败的语句。

## 变更分类约定

本站使用四类标题，与仓库 `CHANGELOG.md` 保持一致：

| 标题 | 含义 |
| --- | --- |
| 新增 | 向后兼容的新功能 |
| 变更 | 行为或接口的调整，可能影响现有集成 |
| 修复 | 缺陷修复 |
| 升级注意 | 部署前必须知晓的迁移、环境变量与行为变化 |

相关页面：[发布与分支](/keel/docs/release-workflow/)、[数据库迁移](/keel/docs/migrations/)。
