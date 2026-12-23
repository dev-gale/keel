---
name: keel-role
description: 修改 Keel 角色数据范围、启停逻辑、超级管理员保护或授权抽屉时使用。
---
# 角色范围与菜单授权

## 追踪入口
- 从 `/system/roles` 进入 `frontend/src/pages/system/role/index.tsx`，对照 `frontend/src/services/system/role.ts` 的 `getRole`、`grantRoleMenus`。
- 沿 `server/internal/modules/system/role/routes.go` 找到 `handler.go` 同名方法，核对 `server/migrations/000016_single_instance_baseline.up.sql` 的菜单与接口绑定。

| 接口 | 处理方法 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/roles` | `List` | `system_role` |
| `GET /api/v1/roles/options` | `Options` | `system:user:create`、`system:user:update`、`system:user:assign`、`system_role` |
| `GET /api/v1/roles/:id` | `Get` | `system_role` |
| `POST /api/v1/roles` | `Create` | `system:role:create` |
| `PUT /api/v1/roles/:id` | `Update` | `system:role:update` |
| `PUT /api/v1/roles/:id/status` | `SetStatus` | `system:role:update` |
| `DELETE /api/v1/roles/:id` | `Delete` | `system:role:delete` |
| `PUT /api/v1/roles/:id/menus` | `AssignMenus` | `system:role:menus` |

## 变更步骤与副作用
1. 所有写入口保留 `RequireAllDataScope`。列表不提供 `menu_ids`，打开授权抽屉用详情回填，再结合 `listMenus` 生成勾选树。
2. 区分授权和预览：页面另调 `listAPIs`，不是 `listAPIOptions`。若预览缺失，分别查 `system_menu`、`system_api` 的读权限与分页。
3. 对照 `model.go` 和 `service.go` 的 `validateDataScope`：新建默认 `self`，另有 `all`、`org`、`org_children`、`custom_org`；自定义至少选一个组织。
4. 更新角色信息替换 `sys_role_orgs`；授权用 `AssignMenus`，经 `completeMenuIDs` 补齐祖先、拒绝未知节点和环，再替换 `sys_role_menus`。
5. 更新、启停、授权都经 `revokeRoleUsers` 撤销成员会话并排队重载策略。删除前检查 `sys_user_roles`，有成员返回冲突。
6. `super_admin` 不得改编码、禁用、删除或缩小 `all` 范围。不要把编码保护误作显示名称不可改。

## 最小测试
- 在 `server` 运行 `go test ./internal/modules/system/role -run TestCompleteMenuIDs`，再验证仅选按钮后详情含祖先。
- 用空组织提交 `custom_org` 应失败；用已有成员的角色改范围，确认旧会话失效、重新登录后数据可见范围变化。

关联技能：[keel-menu](../keel-menu/SKILL.md)、[keel-org](../keel-org/SKILL.md)、[keel-user](../keel-user/SKILL.md)、[keel-api](../keel-api/SKILL.md)。
