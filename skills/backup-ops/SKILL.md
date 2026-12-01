---
name: backup-ops
description: 使用仓库的 PostgreSQL 备份、隔离恢复校验与恢复脚本。
---

# PostgreSQL 备份与恢复

在仓库根目录执行以下命令。仅处理基于 `000016_single_instance_baseline` 安装的新实例归档；不要将恢复当作旧库升级或数据合并。使用兼容版本的 `pg_dump`、`pg_restore`、`psql`，向各命令独立注入维护凭据。

## 1. 生成备份

为备份进程单独设置 `BACKUP_DATABASE_DSN`，使用当前新实例的 `keel_migrator` 普通连接串（不带 `x-migrations-*`）。不要向 API 提供维护凭据。

```bash
make backup
```

确认 `backups/` 下的 `.dump`、`.dump.sha256` 和 `.dump.meta.json` 已生成。定期备份时由部署环境的调度器运行 `scripts/backup-postgres.sh`，保存退出状态和产物。数据库备份中的文件记录是元数据，实际上传文件需按存储后端单独备份。

## 2. 在隔离库验证恢复

配置 `VERIFY_ADMIN_DSN` 指向隔离 PostgreSQL 的 `postgres` 维护库，角色须能创建和删除临时库；使用实际的归档路径。

```bash
make verify-restore FILE=backups/postgres-YYYYMMDD-HHMMSS.dump
```

脚本校验可用的 SHA-256 文件、恢复到临时数据库、验证迁移状态与关键表，输出 `backups/restore-verify-*.json` 并清理临时数据库。检查脚本退出状态和报告里的 `migration_dirty`、迁移版本及用户、角色、菜单、API 和文件计数。

## 3. 执行恢复与检查

完成隔离校验后，准备另一个已初始化角色和 schema、但未执行迁移的空库。以该库 `keel_migrator` 的普通 PostgreSQL URL 设置 `RESTORE_DATABASE_DSN`。交互输入 `RESTORE` 前核对目标，绝不指向现有实例。

```bash
make restore FILE=backups/postgres-YYYYMMDD-HHMMSS.dump
```

确认应用 `/health/ready`、登录及关键只读查询正常，核对迁移版本和核心数据，并抽查上传文件能否从对应存储读取。
