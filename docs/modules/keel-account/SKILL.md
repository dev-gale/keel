---
name: keel-account
description: 修改账户安全页的 MFA 启停、恢复码、OIDC 解绑、设备会话撤销或强制重新登录时使用。
---
# 维护当前账户安全

定位 `frontend/src/pages/account/security/index.tsx` 的 `SecurityPage`。本页操作当前身份，不是管理员重置其他用户安全设置的入口。
`frontend/config/routes.account.ts` 将 `/account/security` 注册为 `protectedRoute`；`canPath` 对已有 `profile` 的账户路径放行，不能据此跳过服务端校验。

## 数据与副作用
- 对照 `frontend/src/services/auth.ts`：`getSecurityInfo` 读取 `/auth/security`，`listSessions` 读取 `/auth/sessions`。分别维护加载状态，避免一项失败阻塞另一项。
- `revokeSession` 按会话编号发送 `DELETE`；对 `current` 或已有 `revoked_at` 的行不显示撤销操作。
- `unlinkOIDC` 按 `provider` 删除关联，成功后重读安全信息；不要仅删除本地列表项。

## 变更步骤
1. 区分 `mfa_required` 策略和 `mfa_enabled` 实际状态。用 `setupAccountMFA` 获取绑定信息，`confirmAccountMFA` 提交验证码；停用通过 `disableAccountMFA` 提交密码。
2. 处理确认结果时分别判断 `re_login_required` 和 `recovery_codes`。两者同时存在时设置 `pendingRelogin`，等待恢复码弹窗关闭再退出。
3. 复用 `leaveForRelogin` 清理 `clearClientSession` 对应的客户端状态、清空 `profile` 并替换到 `/user/login`，不要持久化恢复码。
4. 撤销成功后调用 `loadSessions`，失败时释放行级等待状态并保留原记录。

## 最小验证
从仓库根执行 `npm --prefix frontend run typecheck`。
对照确认回调检查有无恢复码、是否要求重登的四种组合，并检查当前会话没有撤销按钮。

关联技能：[keel-login](../keel-login/SKILL.md)、[keel-ui](../keel-ui/SKILL.md)。
