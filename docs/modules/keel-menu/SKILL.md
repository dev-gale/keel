---
name: keel-menu
description: 修改 Keel 目录嵌套、菜单类型转换、按钮权限码或菜单绑定接口时使用。
---
# 菜单层级与接口绑定

## 追踪入口
- 从 `/system/menus` 进入 `frontend/src/pages/system/menu/index.tsx`，对照 `frontend/src/services/system/menu.ts` 的 `listMenus`、`createMenu`、`updateMenu`。
- 沿 `server/internal/modules/system/menu/routes.go` 找到 `handler.go` 同名方法，核对 `server/migrations/000016_single_instance_baseline.up.sql` 的菜单与接口绑定。

| 接口 | 处理方法 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/menus` | `List` | `system_menu` |
| `GET /api/v1/menus/:id` | `Get` | `system_menu` |
| `POST /api/v1/menus` | `Create` | `system:menu:create` |
| `PUT /api/v1/menus/:id` | `Update` | `system:menu:update` |
| `DELETE /api/v1/menus/:id` | `Delete` | `system:menu:delete` |

## 变更步骤与副作用
1. 列表默认返回树，`flat=true` 取平铺数据。改父节点候选时同步页面 `toParentOptions` 和 `service.go` 的 `canParent`。
2. `directory` 可挂目录、菜单或按钮；`menu` 只能挂按钮；按钮不能做父节点。`checkParent` 最多上溯 50 次，直接父级以上必须是目录。
3. `MenuInput.Normalize` 要求菜单提供 `path` 和 `component`，按钮提供 `perm_code`。变更类型还要通过 `checkChildren`，不能只验证新父级。
4. 写入需 `RequireAllDataScope`。在事务内用 `ValidateAPIs` 校验 `api_ids`，经 `ReplaceAPILinks` 全量改写 `sys_menu_apis`，注意空数组会解绑。
5. 删除只允许叶子；先清接口和 `sys_role_menus` 关系再删 `sys_menus`。增删改均在事务内调用 `EnqueueReload`。

## 最小测试
- 从仓库根运行 `go -C server vet ./internal/modules/system/menu`；手工核对：多级目录下可建菜单与按钮，移到后代和不兼容改型被拒。
- 清空接口再打开编辑框，核对详情与树的 `api_ids`；用仅通过该节点授权的角色检查策略重载后的访问结果。

关联技能：[keel-api](../keel-api/SKILL.md)、[keel-options](../keel-options/SKILL.md)、[keel-role](../keel-role/SKILL.md)、[keel-navigation](../keel-navigation/SKILL.md)、[keel-session](../keel-session/SKILL.md)。
