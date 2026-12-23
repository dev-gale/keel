---
name: keel-login
description: 修改密码登录、验证码、OIDC 入口、登录时 MFA 验证或首次绑定，或排查登录回跳时使用。
---
# 维护登录与二次验证

按 `frontend/config/routes.account.ts` 的 `loginRoutes` 区分 `/user/login` 和 `/user/login/mfa`，不要混用已登录账户的绑定接口。

## 请求与状态
- `frontend/src/pages/user/login/index.tsx` 的 `LoginPage` 通过 `getCaptcha`、`getOIDCProviders` 加载匿名入口。
- `frontend/src/services/auth.ts` 的 `loginRequest` 向 `/auth/login` 提交 `username`、`password` 和可选 `captcha_id`、`captcha_code`，有 `access_token` 才调用 `setAccessToken`。
- `mfa_required` 表示认证尚未完成。将 `mfa_challenge_type`、`mfa_challenge_token` 映射为 `sessionStorage` 中 `mfa_challenge` 的 `type`、`token`，不要记录凭据。

## 变更步骤
1. 修改登录字段时同步表单、服务入参及 `frontend/src/services/types.ts` 的 `LoginResult`，保留普通登录的 `profile` 更新。
2. 进入挑战页前用 `stashRedirect` 暂存回跳目标。检查 `frontend/src/pages/user/login/mfa.tsx` 的 `MFAPage` 在挑战缺失或损坏时返回登录页。
3. `enroll` 分支走 `setupLoginMFA`、`confirmLoginMFA`；其他分支由 `verifyLoginMFA` 在验证码和恢复码接口间选择。
4. 成功后保存令牌；有新恢复码时先展示，再由 `enterSystem` 清除挑战并更新用户状态。
5. 通过 `frontend/src/utils/redirect.ts` 的 `takeRedirect` 取安全目标，依次回退到 `firstMenuPath` 和 `/dashboard`。

## 最小验证
执行 `node --test frontend/tests/routes.test.cjs`，检查普通登录载荷和两条登录路由。
执行 `npm --prefix frontend run typecheck`；另核对挑战失败不会提前进入工作台。

关联技能：[keel-account](../keel-account/SKILL.md)、[keel-navigation](../keel-navigation/SKILL.md)。
