---
name: keel-mfa
description: 修改或排查 Keel 的双因素挑战、绑定与恢复码时使用，定位 Requirement 及关联测试。
---

# 双因素挑战、绑定与恢复码

从仓库根定位 `server/internal/platform/auth/mfa/service.go`，先查 `Requirement`。只核实本次变更涉及的分支。

## 调用链与边界

区分 /auth/mfa/* 登录挑战、/auth/account/mfa/* 本人设置与用户管理的管理员重置。涉及 auth_factors、auth_recovery_codes，跨模块依赖从 ports.go 查。

## 修改要点

按 CreateChallenge、SetupEnrollment、ConfirmEnrollment、VerifyTOTP、VerifyRecovery 跟踪状态。不能混用挑战身份与已登录主体；核对恢复码单次消费、尝试限制、重置后会话撤销和敏感字段展示期限。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/auth/...`。检查 TestMFAEnrollmentVerificationAndRecovery、TestMFASuperEnrollmentChallenge、TestMFAAttemptThrottling。

相关：[auth](../keel-auth/SKILL.md)、[account](../keel-account/SKILL.md)、[user](../keel-user/SKILL.md)、[session](../keel-session/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
