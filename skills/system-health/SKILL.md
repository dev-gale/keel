---
name: system-health
description: 解读就绪检查与依赖状态，按类型、时间和用户名巡检日志。
---

# 系统健康巡检

## 1. 检查服务和依赖

```http
GET /health/live
GET /health/ready
```

- `/health/live` 返回 200 表示 API 进程可响应。
- `/health/ready` 返回 200 且 `postgres`、`redis` 均为 `true`，表示两个依赖通过检查。
- `/health/ready` 返回 503 且 `postgres: false` 时，检查数据库连通性。此时 Redis 字段可能省略。
- `postgres: true`、`redis: false` 表示数据库通过且 Redis 检查失败，检查 Redis 连通性和认证配置。
- 初次部署若 API 尚未监听，先检查独立迁移是否在新空库成功完成，再核对 API 的运行连接；不要把 DDL 凭据给 API，也不要对旧库运行迁移。

## 2. 巡检统一日志

用现有后台会话的 Bearer Access Token 和 payload v1 通道请求 `/api/v1/logs`，通道和登录步骤见 `user-management`。

```http
GET /api/v1/logs?type=request&result=failed&page=1&page_size=20
GET /api/v1/logs?type=login&username=demo&result=denied
GET /api/v1/logs?type=operation&start_at=2026-01-01T00:00:00Z&end_at=2026-01-02T00:00:00Z
```

1. 根据问题选择 `request`、`login` 或 `operation`，使用 RFC3339 时间戳，起止跨度最多 90 天。
2. 检查 `result`、`status_code`、`reason_code` 及 `latency_ms`，用 `request_id` 串联同一次请求的记录。
3. 需要后续处理时记录时间窗、请求 ID 和受影响的依赖或接口。
