---
name: keel-backup
description: 维护 Keel 的备份、隔离恢复验证与文件一致性时使用，定位 deploy/verify-restore.sh 并检查跨模块影响。
---

# 备份、隔离恢复验证与文件一致性

## 入口和契约

打开 `deploy/verify-restore.sh`。区分 deploy/backup-postgres.sh、verify-restore.sh 与 restore-postgres.sh。验证脚本检查输入、可用时核对 .sha256，使用 VERIFY_ADMIN_DSN 和临时库生成报告。

## 修改步骤

先读 docs/deployment-notes.md，区分维护连接及备份、恢复目标。数据库备份不包含外部对象，另核对 deploy/check-file-consistency.sh。涉及真实恢复必须确认目标、授权、回退备份及停写窗口。

## 最小验证

仓库根运行 `bash -n deploy/verify-restore.sh`。先逐个 bash -n 检查脚本；仅在隔离实例验证校验失败、成功恢复及临时资源清理。不要向仓库写入备份或凭据。

按需阅读：[migrations](../keel-migrations/SKILL.md)、[storage](../keel-storage/SKILL.md)、[ops](../keel-ops/SKILL.md)。
