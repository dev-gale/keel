---
name: keel-audit
description: 修改 Keel 请求、操作或登录日志，排查审计漏记、数据范围、时间过滤或保留周期时使用。
---
# 审计采集与日志检索

## 追踪入口
- 从 `/system/logs` 进入 `frontend/src/pages/system/log/index.tsx`，对照 `frontend/src/services/system/log.ts` 的 `listLogs`、`SysLog`。
- 沿 `server/internal/modules/basic/audit/routes.go` 找到 `handler.go` 同名方法，核对 `server/migrations/000016_single_instance_baseline.up.sql` 的菜单与接口绑定。

| 接口 | 处理方法 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/logs` | `List` | `system_log` |

## 变更步骤与副作用
1. 查询入口只有 `List`，写入从 `middleware.go` 的 `Middleware` 追踪。请求记录入队后，匹配的变更请求另记操作日志，排除认证前缀、`/mcp` 和 `unmatched`。
2. `service.go` 异步消费队列，请求日志批量写，其他类型逐条写；队列满可能丢记录。排查缺失时检查队列告警、批量持久化错误和 `Close` 排空。
3. 在 `dto.go` 的 `logListQuery` 校验 `mine`、`success` 和 `start_at`、`end_at`。时间用 RFC3339，双端区间不能倒序或超过 90 天。
4. `query_service.go` 将 `mine` 限定到当前用户；`gorm_repository.go` 对受限范围的登录记录按用户名匹配用户，操作和请求按 `user_id`。`success` 会额外限定为登录类型。
5. 新增字段对齐 `sys_logs`、`ToLogView` 与日志列；按 `created_at`、`id` 倒序核查翻页。`jobs.go` 调 `Cleanup`，操作保留 30 天，登录与请求保留 180 天。

## 最小测试
- 从仓库根运行 `go -C server vet ./internal/modules/basic/audit`；手工核对：恰好 90 天、超限、反向时间及非法布尔值。
- 用相同 `request_id` 追踪一次普通写请求的两类记录；对比受限用户的 `mine=true` 和登录成功筛选，确认无越界数据。

关联技能：[keel-job](../keel-job/SKILL.md)、[keel-user](../keel-user/SKILL.md)、[keel-role](../keel-role/SKILL.md)。
