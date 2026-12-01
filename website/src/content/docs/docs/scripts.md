---
title: 脚本与命令
description: Makefile、独立迁移、新实例备份验证及常用脚本的用法与环境变量。
---

以下命令从仓库根目录运行。`scripts/` 下的脚本也可由运维调度器独立调用。

## Makefile 目标

| 目标 | 用途 |
| --- | --- |
| `make dev-server` | 启动 Go API，默认读取 `configs/server.local.yaml`；只执行应用种子，不迁移 |
| `make dev-web` | 启动前端开发服务器 |
| `make migrate-up` | 调用 `scripts/migrate.sh`，仅执行迁移，不启动服务 |
| `make compose-up` / `make compose-down` | 启停 Compose 项目；完整启动命令及所需变量见[快速开始](/keel/guide/getting-started/) |
| `make test` / `make test-race` | Go 测试 / 竞态检查 |
| `make lint` / `make build` | 后端 vet 与前端检查 / 编译后端与前端 |
| `make backup` | 生成 PostgreSQL 备份 |
| `make verify-restore FILE=<dump>` | 在隔离临时库验证归档 |
| `make restore FILE=<dump>` | 恢复归档至明确指定的目标库 |
| `make check-files` | 比对数据库文件元数据与本地文件 |
| `make check` | 运行 `scripts/check.sh`，检查 Go 与前端 |

`make dev-server CONFIG=../configs/server.prod.example.yaml` 可覆盖 API 配置。`scripts/dev.sh` 同时运行 API 和前端，`SERVER_CONFIG` 可覆盖其 API 配置路径。两者都要求事先完成数据库迁移，不需要迁移凭据。

## 独立迁移：scripts/migrate.sh

首次安装只对明确指定的**新空库**执行 `000016_single_instance_baseline`。为命令提供 DDL 角色的 URL；此处 `NEW_DATABASE_MIGRATOR_URL` 代表部署侧注入的凭据：

```bash
MIGRATION_DATABASE_DSN="$NEW_DATABASE_MIGRATOR_URL" make migrate-up
```

脚本调用 `go run ./cmd/migrate`，不接收 YAML 路径，也不从 `DATABASE_DSN` 获取凭据。成功后再启动 API；API 的 `DATABASE_DSN` 使用另一个最小权限角色。模块迁移版本检查为 `./scripts/check-migrations.sh`，也可加目标分支参数以检查新增版本高于目标分支。详见[数据库迁移](/keel/docs/migrations/)。

## 备份、隔离验证与恢复

只使用当前单实例基线实例的归档，不用于旧数据库升级或数据合并。数据库归档只含上传文件的元数据，文件内容应单独备份。

1. **备份**：向备份命令单独提供 `BACKUP_DATABASE_DSN`，按 `.env.example` 使用新库的 `keel_migrator`，URL 不含 `x-migrations-*` 选项。运行 `make backup`（`scripts/backup-postgres.sh`），生成 `backups/postgres-<时间戳>.dump`、`.dump.sha256` 和 `.dump.meta.json`。脚本用 `pg_restore --list` 检查归档能读。
2. **验证**：用 `VERIFY_ADMIN_DSN` 指定隔离维护连接（URL 指向 `postgres` 库，允许创建、删除临时库），运行 `make verify-restore FILE=backups/postgres-<时间戳>.dump`（`scripts/verify-restore.sh`）。脚本在有校验文件时验证 SHA-256，将归档恢复到临时库，检查迁移版本、`dirty` 和核心表计数，生成 `backups/restore-verify-*.json` 后清理临时库。失败时退出码非零，适合接巡检告警。
3. **恢复**：另建隔离空库，按 `deploy/postgres-init.sh` 准备角色、schema 和默认授权，**不先运行迁移**。用该库 `keel_migrator` 的普通 PostgreSQL URL 设置 `RESTORE_DATABASE_DSN`，运行 `make restore FILE=backups/postgres-<时间戳>.dump`（`scripts/restore-postgres.sh`），核对目标后输入 `RESTORE`。归档不创建 PostgreSQL 角色；对象和迁移状态由归档恢复，授权沿用目标的默认权限。
4. **复核**：启动前检查迁移状态与核心数据量；用 `/health/ready`、登录、关键只读查询和文件下载验证已恢复的实例。

## 文件与代码检查

`make check-files` 查询 `sys_files` 的本地对象并与文件系统比对。使用仅有读权限的 `DATABASE_DSN`，`LOCAL_STORAGE_ROOT` 应指向新实例的上传目录。脚本排除 `.upload-*` 临时文件，写入 `backups/file-consistency-*.json`；有缺失或孤立文件时非零退出。

`make check` 执行 Go 格式、vet、测试等检查及前端类型检查、lint 和构建。依赖 PostgreSQL 或 Redis 的用例需要专用测试环境；未提供依赖的检查通过，不代表数据库集成测试都已运行。

## 脚本变量速查

| 脚本 | 必需变量 | 常用可选变量 |
| --- | --- | --- |
| `migrate.sh` | `MIGRATION_DATABASE_DSN` | — |
| `dev.sh` | API 运行环境变量 | `SERVER_CONFIG` |
| `backup-postgres.sh` | `BACKUP_DATABASE_DSN` | `PG_DUMP`、`PG_RESTORE` |
| `verify-restore.sh` | `VERIFY_ADMIN_DSN` | `PSQL`、`PG_RESTORE` |
| `restore-postgres.sh` | `RESTORE_DATABASE_DSN` | `PSQL`、`PG_RESTORE` |
| `check-file-consistency.sh` | `DATABASE_DSN` | `LOCAL_STORAGE_ROOT`、`PSQL` |

脚本使用的维护凭据仅注入对应进程，不放进 API 环境。相关页面：[部署与运维](/keel/guide/deploy/)、[配置项参考](/keel/docs/configuration/)、[Agent Skills](/keel/docs/skills/)。
