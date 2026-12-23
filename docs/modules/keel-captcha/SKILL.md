---
name: keel-captcha
description: 修改或排查 Keel 的验证码和登录限流时使用，定位 RecordFailure 及关联测试。
---

# 验证码和登录限流

从仓库根定位 `server/internal/platform/auth/captcha/captcha.go`，先查 `RecordFailure`。只核实本次变更涉及的分支。

## 调用链与边界

GET /api/v1/auth/captcha 对应 auth.Handler.Captcha。启用时 Service.New 返回 captcha_id 和图片，Redis 按挑战 ID 保存答案摘要两分钟；关闭时只返回状态。

## 修改要点

先区分验证码 Verify 消费和 Allowed 的账号/IP 计数；同时核对失败 RecordFailure 与成功 ClearFailures。登录页字段与 frontend/src/services/auth.ts 对齐，不把答案写进日志。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/auth/...`。用隔离 Redis 校验过期、重复使用、失败窗口和成功后清理；普通登录请求另跑 frontend 下的 node --test tests/routes.test.cjs。

相关：[auth](../keel-auth/SKILL.md)、[redis](../keel-redis/SKILL.md)、[login](../keel-login/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
