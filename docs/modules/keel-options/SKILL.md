---
name: keel-options
description: 修改 Keel 角色、职位和 API 的远程选项搜索、禁用项回显、已选 ID 合并或查询上限时使用。
---
# 共享选项查询

## 追踪入口
- 从 `frontend/src/pages/system/user/index.tsx` 的 `loadRoleOptions`、`loadPositionOptions` 追到 `frontend/src/services/system/role.ts`、`frontend/src/services/system/position.ts`。
- 菜单编辑走 `frontend/src/pages/system/menu/index.tsx` 的 `loadApiOptions` 和 `frontend/src/services/system/api.ts` 的 `listAPIOptions`。
- 没有独立选项路由。沿 `server/internal/modules/system` 下各资源的 `routes.go`、`Handler.Options`、`Service.Options`、仓储 `Options` 进入 `server/internal/modules/system/options/options.go`。

## 接口与授权
按 `server/migrations/000016_single_instance_baseline.up.sql` 的 `sys_menu_apis` 核对各入口，以下绑定任选其一。

| 接口 | 来源表 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/roles/options` | `sys_roles` | `system_role`、`system:user:create`、`system:user:update`、`system:user:assign` |
| `GET /api/v1/positions/options` | `sys_positions` | `system_position`、`system:user:create`、`system:user:update` |
| `GET /api/v1/apis/options` | `sys_apis` | `system_api`、`system:menu:create`、`system:menu:update`、`system:role:menus` |

## 变更步骤与副作用
1. 将 `keyword` 和 `ids` 分别映射到 `Query.Keyword` 和 `Query.CSV`。`Query.Validate` 去首尾空白、拒绝关键词中的零字节，并将逗号分隔的正整数去重。
2. 在各自 `gorm_repository.go` 传固定搜索列与排序。角色、职位搜 `code` 和 `name`，API 搜 `path`、`name` 和 `group_name`；保留 `List` 对通配符的转义。
3. 无 ID 时仅返回启用项；仅传 ID 时只返回指定项，包括禁用项。两者都有时取已选项与匹配的启用项的并集，已选优先。
4. 三种查询都受 `Limit = 50` 限制，不保证按输入 ID 顺序返回。`View` 只有 `id`、`label`、`status`，其中 `label` 来自 `name`，不可当完整资源使用。

## 最小测试
- 在 `server` 运行 `go test ./internal/modules/system/options -run TestOptionsQuerySQL`，覆盖仅 ID、仅关键词和混合查询。
- 传 `ids=1,1,0` 应被拒；用已停用职位配合不匹配的关键词检查已选优先，再检查超过 50 个候选时的截断。
- 用只有用户编辑授权的账号验证能取角色和职位选项，不因此获得完整列表权限。

关联技能：[keel-user](../keel-user/SKILL.md)、[keel-menu](../keel-menu/SKILL.md)、[keel-role](../keel-role/SKILL.md)、[keel-position](../keel-position/SKILL.md)、[keel-api](../keel-api/SKILL.md)。
