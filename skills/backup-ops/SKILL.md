---
name: backup-ops
description: 使用仓库的 PostgreSQL 备份、隔离恢复校验与恢复脚本。
---

# PostgreSQL 备份与恢复

在仓库根目录执行以下命令。使用与数据库版本兼容的 `pg_dump`、`pg_restore`、`psql`，通过运行环境注入 DSN。

## 1. 生成备份

为备份进程设置 `DATABASE_DSN`，运行与运维任务相同的仓库脚本。

```bash
make backup
```

确认 `backups/` 下的 `.dump`、`.dump.sha256` 和 `.dump.meta.json` 已生成。定期备份时由部署环境的调度器运行 `scripts/backup-postgres.sh`，保存退出状态和产物。数据库备份中的文件记录是元数据，实际上传文件需按存储后端单独备份。

## 2. 在隔离库验证恢复

配置 `VERIFY_ADMIN_DSN` 指向可创建临时数据库的维护连接，然后使用真实归档路径运行。

```bash
make verify-restore FILE=backups/postgres-YYYYMMDD-HHMMSS.dump
```

脚本校验可用的 SHA-256 文件、恢复到临时数据库、验证迁移状态与关键表，输出 `backups/restore-verify-*.json` 并清理临时数据库。检查脚本退出状态和报告里的 `migration_dirty`、迁移版本及用户、角色、菜单、API 和文件计数。

## 3. 执行恢复与检查

完成隔离校验、确认目标与恢复窗口后，为命令设置 `RESTORE_DATABASE_DSN`。脚本会覆盖目标库中匹配的对象，交互输入 `RESTORE` 前核对目标。

```bash
make restore FILE=backups/postgres-YYYYMMDD-HHMMSS.dump
```

确认应用 `/health/ready`、登录及关键只读查询正常，核对迁移版本和核心数据，并抽查上传文件能否从对应存储读取。
