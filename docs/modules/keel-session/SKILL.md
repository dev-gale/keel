---
name: keel-session
description: 修改或排查 Keel 的会话签发、刷新轮换与撤销时使用，定位 Issue 及关联测试。
---

# 会话签发、刷新轮换与撤销

从仓库根定位 `server/internal/platform/auth/session/service.go`，先查 `Issue`。只核实本次变更涉及的分支。

## 调用链与边界

沿 Issue → LoadProfileWithDB → ProfileFrom → BuildMenuTree 查导航。普通用户通过 sys_role_menus 获取授权；隐藏祖先不提升其后代，按钮权限与导航分开。

## 修改要点

签发和 Refresh 需要独立提交；检查 auth_sessions、auth_refresh_tokens 行锁、代次与用户安全版本。提交后才发布缓存；同步检查 cache.go、revoke.go 的补偿、Reconcile 和 HandlePurge，不能只删 Redis。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/auth/...`。重点看 TestRefreshTokenConcurrencyAndReplay、TestRevokeDuringSessionIssue 和四级菜单乱序组树。

相关：[token](../keel-token/SKILL.md)、[auth](../keel-auth/SKILL.md)、[role](../keel-role/SKILL.md)、[menu](../keel-menu/SKILL.md)、[outbox](../keel-outbox/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
