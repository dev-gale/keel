---
name: keel-job
description: 修改 Keel 定时任务目标、Cron 表达式、调度重载、手动触发或执行历史时使用。
---
# 定时任务与运行记录

## 追踪入口
- 从 `/infrastructure/jobs` 进入 `frontend/src/pages/infrastructure/job/index.tsx`，对照 `frontend/src/services/infrastructure/job.ts` 的 `saveJob`、`triggerJob`、`listJobRuns`。
- 沿 `server/internal/modules/basic/job/routes.go` 找到 `handler.go` 同名方法，核对 `server/migrations/000016_single_instance_baseline.up.sql` 的菜单与接口绑定。

| 接口 | 处理方法 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/jobs` | `List` | `infra_job` |
| `POST /api/v1/jobs` | `Create` | `infrastructure:job:create` |
| `PUT /api/v1/jobs/:id` | `Update` | `infrastructure:job:update` |
| `DELETE /api/v1/jobs/:id` | `Delete` | `infrastructure:job:delete` |
| `PUT /api/v1/jobs/:id/status` | `SetStatus` | `infrastructure:job:status` |
| `POST /api/v1/jobs/:id/trigger` | `Trigger` | `infrastructure:job:trigger` |
| `GET /api/v1/jobs/:id/runs` | `Runs` | `infra_job` |
| `GET /api/v1/job-runs/:id` | `GetRun` | `infra_job` |

## 变更步骤与副作用
1. `dto.go` 的 `Input.Validate` 校验 `cron_expr`、合法 JSON 字符串 `params_json`（最多 4096 字符）和超时上限 3600 秒。`scheduler.go` 使用 `cron.ParseStandard` 与本地时区。
2. 增加 Go 目标先查 `jobs.go` 的 `registerBuiltins`；`ValidateTarget` 只接受已注册的 `go` 目标或 `HTTPTargets` 白名单中的 `http` 键。
3. `sys_jobs` 未删除名称唯一。增删改、启停落库后调用 `Scheduler.Reload`，只调度启用项；失败先核对持久化状态，不要直接重复创建。
4. `GetScoped` 按创建者限制访问；查 `sys_job_runs` 详情还需按 `run.JobID` 校验任务范围。手动触发不经过启用列表。
5. 可选 `Idempotency-Key` 最多 128 字节，`TriggerIdempotency` 按用户和键预占 5 分钟，不含任务 ID。手动与计划执行共用 `lock:job:%d`，计划槽另有 `job_id`、`scheduled_at` 唯一索引。

## 最小测试
- 从仓库根运行 `go -C server vet ./internal/modules/basic/job`；手工核对：无效表达式、未知目标和非法参数不能保存。
- 隔离环境用无副作用目标重复提交同一键，第二次应冲突；检查运行列表、越界详情拒绝及停用后的下次运行时间。

关联技能：[keel-file](../keel-file/SKILL.md)、[keel-audit](../keel-audit/SKILL.md)。
