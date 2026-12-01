---
title: 脚本与命令
description: Makefile 目标、scripts 目录下每个脚本的用途、用法与依赖环境变量
---

仓库根目录的 `Makefile` 是常用操作的统一入口，`scripts/` 下的 shell 脚本可脱离 Make 直接调用（适合放进部署环境的调度器）。

## Makefile 目标

`Makefile` 顶部的 `CONFIG ?= ../configs/server.local.yaml` 是两个后端目标的默认配置路径。

| 目标 | 实际命令 | 用途 |
| --- | --- | --- |
| `make dev-server` | `cd server && go run ./cmd/api -config $(CONFIG)` | 启动后端；启动时自动执行迁移与种子 |
| `make dev-web` | `cd frontend && npm run dev` | 启动前端 dev server（端口 8000） |
| `make test` | `cd server && go test ./...` | 后端单测 |
| `make test-race` | `cd server && go test -race ./...` | 竞态检测 |
| `make lint` | `go vet ./...` + `npm run typecheck` + `npm run lint` | 后端 vet 与前端类型/检查 |
| `make build` | `cd server && go build ./...` + `npm run build` | 编译后端、构建前端产物 |
| `make migrate-up` | `cd server && go run ./cmd/migrate -config $(CONFIG)` | 仅执行迁移，不启动服务 |
| `make compose-up` / `make compose-down` | `docker compose up -d` / `down` | 起停依赖（Postgres、Redis，`--profile full` 含 server） |
| `make backup` | `./scripts/backup-postgres.sh` | 生成 PostgreSQL 备份 |
| `make restore FILE=<dump>` | `./scripts/restore-postgres.sh <dump>` | 恢复到目标库 |
| `make verify-restore FILE=<dump>` | `./scripts/verify-restore.sh <dump>` | 在临时库验证备份可恢复 |
| `make check-files` | `./scripts/check-file-consistency.sh` | 比对文件元数据与本地对象 |
| `make check` | `./scripts/check.sh` | 全量检查（格式化 / vet / 测试 / 漏洞扫描 / 前端） |

覆盖配置路径：

```bash
make dev-server CONFIG=../configs/server.prod.example.yaml
```

## scripts/backup-postgres.sh

`pg_dump` 自定义格式备份，附带校验与元数据。

```bash
export DATABASE_DSN='postgres://backup@127.0.0.1:5432/keel?sslmode=disable'
./scripts/backup-postgres.sh
```

行为：

- 缺少 `DATABASE_DSN` 时立即失败；
- `umask 077`，文件权限收紧；
- 输出到 `backups/postgres-<YYYYmmdd-HHMMSS>.dump`，格式 `custom`、`--no-owner --no-privileges`；
- 立即用 `pg_restore --list` 验证归档可读；
- 生成同名 `.dump.sha256`（`sha256sum` 缺失时退回 `shasum -a 256`）与 `.dump.meta.json`（文件名、sha256、字节数、UTC 创建时间）。

数据库备份只含**文件元数据**，实际上传对象需按存储后端单独备份。

## scripts/restore-postgres.sh

```bash
export RESTORE_DATABASE_DSN='postgres://admin@127.0.0.1:5432/keel?sslmode=disable'
./scripts/restore-postgres.sh backups/postgres-20261201-030000.dump
```

`pg_restore --clean --if-exists --no-owner --no-privileges`，会覆盖目标库中同名对象。脚本要求交互输入 `RESTORE` 才继续，非交互环境需要自行包装（例如 `printf 'RESTORE\n' |`）。恢复目标由 `RESTORE_DATABASE_DSN` 决定，与备份时的 `DATABASE_DSN` 互不影响。

## scripts/verify-restore.sh

在隔离的临时库里试恢复，不触碰生产库。

```bash
export VERIFY_ADMIN_DSN='postgres://admin@127.0.0.1:5432/postgres?sslmode=disable'
./scripts/verify-restore.sh backups/postgres-20261201-030000.dump
```

流程：

1. 若存在 `.sha256` 文件，先校验归档完整性；
2. 用 `VERIFY_ADMIN_DSN` 创建 `keel_verify_<时间戳>_<pid>` 临时库；
3. `pg_restore --exit-on-error` 恢复；
4. 断言表数量 ≥20、`schema_migrations` 有版本且 `dirty` 为假、用户/角色/菜单/API 计数均 ≥1；
5. 写入 `backups/restore-verify-<时间戳>.json` 报告；
6. `trap` 清理时 `DROP DATABASE ... WITH (FORCE)`。

任一项断言失败退出码非零，适合直接接巡检告警。

## scripts/check-file-consistency.sh

校验 `sys_files` 中 `provider = 'local'` 的对象键与磁盘文件是否一致。

```bash
export DATABASE_DSN='postgres://readonly@127.0.0.1:5432/keel?sslmode=disable'
export LOCAL_STORAGE_ROOT='./server/data/uploads'   # 可选，默认该路径
./scripts/check-file-consistency.sh
```

- 存储根目录不存在直接失败；
- 磁盘侧排除 `.upload-*` 临时文件；
- 输出 `backups/file-consistency-<时间戳>.json`，包含库内对象数、磁盘对象数、缺失数、孤立数；
- 有缺失或孤立对象时打印前 20 条并以非零退出。

## scripts/check.sh

提交前的完整检查，串行执行且任一步失败即中断：

```bash
./scripts/check.sh
```

1. `gofmt -l ./cmd ./internal ./migrations` 有输出即失败；
2. `go vet ./...`；
3. `go test ./...`；
4. `go run golang.org/x/vuln/cmd/govulncheck@latest ./...`（需要网络）；
5. 前端 `npm run typecheck`、`npm run lint`、`npm run build`。

集成测试会读取 `TEST_DATABASE_DSN`、`TEST_RUNTIME_DATABASE_DSN`、`TEST_REDIS_ADDR`，缺省时相关用例自动跳过，因此不配这三个变量 `check.sh` 也能通过，但覆盖度会下降。

## scripts/dev.sh

一条命令同时起后端与前端。

```bash
./scripts/dev.sh
# 或指定配置
SERVER_CONFIG=configs/server.prod.example.yaml ./scripts/dev.sh
```

后端 `go run ./cmd/api -config "../$SERVER_CONFIG"` 以后台进程启动，前端在前台跑 `npm run dev`；脚本退出时通过 `trap` 结束后端进程。默认配置为 `configs/server.local.yaml`。

## scripts/migrate.sh

```bash
SERVER_CONFIG=configs/server.local.yaml ./scripts/migrate.sh
```

等价于 `cd server && go run ./cmd/migrate -config ../configs/server.local.yaml`，只跑迁移并打印 `database migrations are up to date`。适合在发布流水线里先于服务启动执行。

## 备份与恢复的推荐顺序

```bash
# 1) 备份
DATABASE_DSN='postgres://backup@db:5432/keel?sslmode=require' make backup

# 2) 在隔离库验证
VERIFY_ADMIN_DSN='postgres://admin@db:5432/postgres?sslmode=require' \
  make verify-restore FILE=backups/postgres-20261201-030000.dump

# 3) 检查报告中的 migration_dirty 与计数后，再决定是否真实恢复
RESTORE_DATABASE_DSN='postgres://admin@db:5432/keel?sslmode=require' \
  make restore FILE=backups/postgres-20261201-030000.dump
```

恢复后应确认 `/health/ready`、登录与关键只读查询正常，核对迁移版本与核心数据量，并抽查上传文件能从对应存储读取。完整操作指引见 [Agent Skills](/keel/docs/skills/) 中的 `backup-ops`。

## 环境变量速查

| 脚本 | 必需变量 | 可选变量 |
| --- | --- | --- |
| `backup-postgres.sh` | `DATABASE_DSN` | `PG_DUMP`、`PG_RESTORE` |
| `restore-postgres.sh` | `RESTORE_DATABASE_DSN` | `PG_RESTORE` |
| `verify-restore.sh` | `VERIFY_ADMIN_DSN` | `PSQL`、`PG_RESTORE` |
| `check-file-consistency.sh` | `DATABASE_DSN` | `LOCAL_STORAGE_ROOT`、`PSQL` |
| `dev.sh` / `migrate.sh` | 无 | `SERVER_CONFIG` |
| `check.sh` | 无 | `TEST_*` 三件套 |

相关页面：[数据库迁移](/keel/docs/migrations/)、[配置项参考](/keel/docs/configuration/)。
