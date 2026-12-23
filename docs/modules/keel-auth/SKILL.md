---
name: keel-auth
description: 修改或排查 Keel 的账号认证与密码登录时使用，定位 CompleteAuthentication 及关联测试。
---

# 账号认证与密码登录

从仓库根定位 `server/internal/platform/auth/service.go`，先查 `CompleteAuthentication`。只核实本次变更涉及的分支。

## 调用链与边界

从 auth/routes.go 区分公开挑战和 RequireAuth 保护的本人操作。Login 处理密码路径，完成认证时衔接 MFA 判定和会话签发；账户接口不是业务 Casbin 分组。

## 修改要点

同步检查 handler.go、password.go、origin.go 和 server/api/modules/auth.yaml。区分挑战与完整登录响应，不在挑战完成前建立正式会话。改密时核对 sys_users.security_version、已有会话及审计。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/auth/...`。覆盖登录成功、禁用用户、改密后旧会话失效和跨来源刷新被拒。

相关：[login](../keel-login/SKILL.md)、[session](../keel-session/SKILL.md)、[mfa](../keel-mfa/SKILL.md)、[captcha](../keel-captcha/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
