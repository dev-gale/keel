---
name: keel-authz
description: 修改或排查 Keel 的Casbin 角色授权与策略热更新时使用，定位 EnqueueReload 及关联测试。
---

# Casbin 角色授权与策略热更新

从仓库根定位 `server/internal/platform/authz/service.go`，先查 `EnqueueReload`。只核实本次变更涉及的分支。

## 调用链与边界

沿 sys_user_roles → sys_role_menus → sys_menu_apis → sys_apis 的有效记录排查；Middleware 和 Authorize 使用策略快照，判定缓存区分用户、方法、路由。

## 修改要点

权限写入在事务内调 EnqueueReload；检查 HandleReload、Redis 版本追赶与快照替换。若变更 policy_index.go，必须证明匹配结果与 Casbin 一致；不要靠菜单可见性判定后端权限。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/authz ./internal/app`。运行 TestIndexedPolicyMatchesCasbin 和 TestPolicySnapshotConcurrentReplacement；集成验证普通角色授权再撤权。

相关：[role](../keel-role/SKILL.md)、[menu](../keel-menu/SKILL.md)、[api](../keel-api/SKILL.md)、[outbox](../keel-outbox/SKILL.md)、[datascope](../keel-datascope/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
