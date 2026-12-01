---
title: 数据库迁移
description: 15 组版本化迁移的清单、命名规范、新增与回滚方式，以及为何不用 AutoMigrate
---

Keel 的数据库变更一律通过版本化 SQL 迁移完成，位于 `server/migrations/`，由 golang-migrate 执行。表 `schema_migrations` 记录当前版本（单行 `version` + `dirty`）。

## 为什么不用 AutoMigrate

贡献指南与代码都明确禁止 GORM 的 AutoMigrate，原因有四点：

1. **RLS 与策略无法表达**。迁移里大量 `ENABLE/FORCE ROW LEVEL SECURITY` 与 `CREATE POLICY tenant_isolation`，AutoMigrate 没有对应能力。
2. **数据搬移需要事务语义**。合并日志表、回填授权链这类操作是数据迁移，不是 DDL。
3. **回滚必须显式**。每个变更都要能回答「怎么退」，AutoMigrate 只能前进。
4. **审计与可重现**。生产库的实际结构与仓库中的 SQL 一一对应，不依赖运行时推断。

迁移文件通过 `go:embed` 打进二进制（`server/migrations/embed.go`），因此 `go run ./cmd/api` 或 `./cmd/migrate` 都不需要迁移文件在磁盘上也能跑。

## 执行机制

- 应用启动时 `database.Migrate(cfg.Database.DSN)` 会先跑完所有未应用的迁移，再启动 HTTP 服务；迁移失败则进程直接退出。
- 迁移使用 `DATABASE_DSN`（迁移账号），不是 `RUNTIME_DATABASE_DSN`。迁移账号需要能绕过行级安全（相关迁移文件内设置了 `SET LOCAL row_security = off`）。
- 需要只跑迁移不启服务时：`make migrate-up` 或 `scripts/migrate.sh`，成功输出 `database migrations are up to date`。
- 每条迁移都在事务内执行；失败时 `schema_migrations.dirty` 置真，后续启动会被 golang-migrate 拒绝，必须先人工修复。

## 迁移清单

| 版本 | 主题 | 主要行为 | down 语义 |
| --- | --- | --- | --- |
| `000001_core` | 核心结构 | 建 22 张基础表（`sys_tenants`、`sys_users`、`sys_roles`、`sys_menus`、`sys_apis`、`sys_files`、`sys_jobs`、`auth_sessions`、`sys_operation_logs` 等） | 可逆，级联删表 |
| `000002_file_security` | 文件扫描 | `sys_files` 加 `scan_status`、`scan_engine`、`scanned_at`、`scan_attempts` 等 8 列、状态约束与扫描队列索引 | 可逆，删列与约束 |
| `000003_auth_security` | 外部身份 | 建 `auth_providers`、`auth_identities`、`auth_factors`、`auth_recovery_codes` | 可逆，四表全删 |
| `000004_auth_security_fix` | 修补 | 为 `auth_recovery_codes` 补 `updated_at` | 可逆，删列 |
| `000005_data_scope` | 数据范围 | `sys_roles.data_scope_reserved` 改名为 `data_scope`，规范化取值并加 CHECK；建 `sys_role_orgs` | 可逆，改回列名并删表 |
| `000006_tenant_rls` | 租户隔离 | 对 24 张表批量开启 RLS 并建 `tenant_isolation` 策略 | 可逆，批量关策略 |
| `000007_platform_rls` | 平台层隔离 | `sys_tenants`、`sys_tenant_packages` 的 RLS（`sys_tenants` 用 `id` 匹配） | 可逆 |
| `000008_platform_sessions` | 平台会话 | `auth_sessions` 加 `platform_session` 与对应索引 | 可逆 |
| `000009_tenant_integrity` | 跨租户完整性 | 为 9 张表建 `(id, tenant_id)` 复合唯一索引，并用复合外键约束租户一致性 | 可逆，删约束与索引 |
| `000010_security_outbox` | 安全版本与 outbox | `sys_users`/`sys_tenants` 加 `security_version`；建 `outbox_events`（RLS + pending 部分索引） | 可逆 |
| `000011_session_security_versions` | 会话版本 | `auth_sessions` 加 `user_sv`、`tenant_sv`、`access_pending_at` 与 pending 索引 | 可逆 |
| `000012_explicit_role_menu_grants` | 授权显式化 | 递归展开：为仅授父节点的旧授权补全子菜单显式行，并为所有授权补齐祖先链 | **no-op**（`SELECT 1`） |
| `000013_file_download_ticket_permission` | 下载票据 | `GET /api/v1/files/:id/download` 的 API 行原位改为 `POST .../download-ticket`（保留 api_id 与授权） | 对称可逆，改回 GET |
| `000014_unified_sys_logs` | 日志三表合一 | 建 `sys_logs`（`type ∈ operation/login/request`），搬移三旧表数据后 DROP，菜单与 API 原位 morph | **尽力而为**，不保证逐行一致 |
| `000015_seed_navigation` | 导航种子 | 73 条 API、51 个菜单节点、71 条菜单-API 关联；图标仅在空值处回填 | **no-op**（数据迁移不可逆） |

合计 15 组、30 个文件（每组 `.up.sql` + `.down.sql`），共约 1038 行 up 迁移。

### 两个 no-op down 的原因

`000012` 与 `000015` 的 down 是 `SELECT 1`，这是设计选择而非遗漏：

- 回填出来的授权行与后续人工显式保存的授权行**无法区分**，删除会误伤运维配置；
- 导航行可能早于迁移存在（早期由 Go 启动种子创���），删除会级联删除用户定制的 `sys_role_menus` 与 `sys_menu_apis` 授权。

降级时保留数据，比「回滚到一半丢授权」更安全。

### 000014 的 down 为何只是尽力而为

`sys_logs` 合并了三张表的共享字段，部分独有字段在合并时按默认值处理。回滚会重建三张旧表并回填，但：

- 主键会重新生成；
- 旧表独有字段取默认值；
- 合并后的角色授权因来源信息已丢失，会被复制到全部三个旧菜单；
- `system_log` 菜单只能 morph 回 `system_operation_log`，登录/请求子菜单需要重建。

因此回滚后不保证与 `000013` 时的状态逐行一致。涉及 `000014` 时必须先做备份并用 `make verify-restore` 验证。

## 命名规范

```text
000012_explicit_role_menu_grants.up.sql
000012_explicit_role_menu_grants.down.sql
```

- 六位零填充序号，连续递增，不复用已发布编号；
- 序号后跟小写下划线短语，描述**主题**而不是动作（`unified_sys_logs` 而非 `merge_logs`）；
- 每组必须同时提供 `.up.sql` 与 `.down.sql`，down 不允许留空文件——即使是有意的 no-op 也要写明 `SELECT 1` 和理由注释；
- 一个迁移只做一件事。需要同时改 DDL 与搬数据时，优先拆成两组。

## 如何新增迁移

1. 确认当前最大编号（当前为 `000015`），新建 `000016_<topic>.up.sql` 与 `.down.sql`。
2. 若涉及 RLS，在文件开头显式声明：

```sql
BEGIN;
SET LOCAL row_security = off;
LOCK TABLE sys_users IN ACCESS EXCLUSIVE MODE;
```

3. 数据搬移写成可重复执行的形态，例如 `INSERT ... SELECT ... WHERE NOT EXISTS (...)` 或 `ON CONFLICT DO NOTHING`。
4. 用 `INSERT INTO sys_apis` 登记新接口（含 `group_name`），否则服务启动时 `verifyRouteRegistry` 会因「受保护路由未登记」直接失败。
5. 本地验证：

```bash
make migrate-up
# 幂等重跑
make migrate-up
```

6. 补集成测试。参考 `server/internal/app/seed_navigation_integration_test.go`，覆盖全新库、幂等重跑、全量授权、软删不复活、down no-op 五类用例。
7. 在 CHANGELOG 的「升级注意」中写明迁移编号与数据影响。

## 如何回滚

golang-migrate 的 down 通过命令执行，仓库没有封装 Make 目标，直接用 migrate CLI（版本需与 `schema_migrations` 兼容）：

```bash
# 回退一组
migrate -path server/migrations -database "$DATABASE_DSN" down 1

# 回退到指定版本
migrate -path server/migrations -database "$DATABASE_DSN" goto 13
```

回滚前必须：

1. 用 `make backup` 生成备份；
2. 用 `make verify-restore` 确认备份可用；
3. 确认目标版本与前端契约一致——例如退回到 `000013` 之前会恢复 `GET /api/v1/files/:id/download`，而前端仍按票据流程调用，下载会 404；
4. 检查是否有 no-op down 的迁移（`000012`、`000015`）——这些迁移的 down 不会改变数据，回退版本号不等于回退数据。

## 迁移与发布的关系

`000014` 改变了接口契约（三个日志端点合并为 `GET /api/v1/logs`），前后端必须同窗口发布。`000015` 改变了导航数据来源（从 Go 启动种子改为 SQL），升级后**被软删的种子菜单不会在重启时复活**。

分支与版本规则见 [发布与分支](/keel/docs/release-workflow/)。

相关页面：[脚本与命令](/keel/docs/scripts/)、[配置项参考](/keel/docs/configuration/)、[常见问题](/keel/docs/faq/)。
