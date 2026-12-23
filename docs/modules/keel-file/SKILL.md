---
name: keel-file
description: 修改 Keel 文件上传、扫描状态、一次性下载票据或对象清理时使用。
---
# 文件上传、复检与票据下载

## 追踪入口
- 从 `/infrastructure/files` 进入 `frontend/src/pages/infrastructure/file/index.tsx`，对照 `frontend/src/services/infrastructure/file.ts` 的 `uploadFile`、`getFileDownloadURL`、`rescanAllFiles`。
- 沿 `server/internal/modules/basic/file/routes.go` 找到 `handler.go` 同名方法，核对 `server/migrations/000016_single_instance_baseline.up.sql` 的菜单与接口绑定。

| 接口 | 处理方法 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/files/:id/download` | `Download` | 一次性 `ticket` |
| `GET /api/v1/files` | `List` | `infra_file` |
| `POST /api/v1/files` | `Upload` | `infrastructure:file:upload` |
| `POST /api/v1/files/:id/download-ticket` | `IssueDownloadTicket` | `infra_file` |
| `POST /api/v1/files/rescan-all` | `RescanAll` | `infrastructure:file:scan` |
| `POST /api/v1/files/:id/rescan` | `Rescan` | `infrastructure:file:scan` |
| `DELETE /api/v1/files/:id` | `Delete` | `infrastructure:file:delete` |

## 变更步骤与副作用
1. 上传读 `multipart` 的 `file`，`source` 默认 `user_upload`。在 `service.go` 核对大小、扩展名和内容检测；对象已写入而 `sys_files` 创建失败时尝试删除对象。
2. `handler.go` 按上传者限定可见范围。单个复检、删除和签票检查访问权；批量复检另需全量数据范围，响应 `queued` 不是已完成数。
3. 关闭扫描时上传直接标为 `clean`；启用则从 `pending` 开始。改 `scan.go` 时保留 `ClaimForScan`、中断回收和最大尝试次数，避免并发重复扫描。
4. 在 `download_ticket.go` 检查签票前的 `ScanClean`；票据在 Redis 保存 60 秒。下载只收一个 `ticket`，以 `GetDel` 消费后匹配文件，`Open` 再检查 `active` 和 `clean`。
5. 删除走 `MarkDeleted`、`Purge`，不是立即删除对象；`jobs.go` 调 `Cleanup` 处理超过 30 天的删除记录，先删对象再 `PurgeHard`。

## 最小测试
- 在 `server` 运行 `go test ./internal/modules/basic/file -run 'TestSanitizeFilename|TestFileType'`；隔离环境补测 `TestConcurrentScansClaimOnlyOnce`。
- 未通过扫描不能签票；通过后同票下载两次，仅首次成功。受限账号批量复检应被拒，越界文件不可签票。

关联技能：[keel-job](../keel-job/SKILL.md)、[keel-audit](../keel-audit/SKILL.md)、[keel-storage](../keel-storage/SKILL.md)、[keel-scanner](../keel-scanner/SKILL.md)。
