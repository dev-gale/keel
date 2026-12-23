---
name: keel-org
description: 修改 Keel 组织树、移动节点、限制根组织创建或排查组织选择器缺项时使用。
---
# 组织树与范围边界

## 追踪入口
- 从 `/system/orgs` 进入 `frontend/src/pages/system/org/index.tsx`，对照 `frontend/src/services/system/org.ts` 的 `listOrgs`、`saveOrg`。
- 沿 `server/internal/modules/system/org/routes.go` 找到 `handler.go` 同名方法，核对 `server/migrations/000016_single_instance_baseline.up.sql` 的菜单与接口绑定。

| 接口 | 处理方法 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/orgs` | `List` | `system_org` |
| `POST /api/v1/orgs` | `Create` | `system:org:create` |
| `PUT /api/v1/orgs/:id` | `Update` | `system:org:update` |
| `DELETE /api/v1/orgs/:id` | `Delete` | `system:org:delete` |

## 变更步骤与副作用
1. 从 `handler.go` 传入请求数据范围，先查 `gorm_repository.go` 的可见集合，再查 `service.go` 的 `buildTree`。父级不在集合中的节点会作为树根显示。
2. 编辑时以真实 `parent_id` 为准，不要把可见树根直接保存为无父级。页面 `toTreeOptions` 排除自身不能代替服务端校验。
3. 新建根节点要求 `scope.All`；受限账号不得把非根节点移至根。更新要用 `GetScoped` 读目标，并用 `CanAccessOrg` 检查新父级。
4. 保留 `validateParent` 最多 50 次上溯，拒绝不存在的父级、自指和环。`sys_orgs` 未删除记录的编码全局唯一，不按父级分组。
5. 删除先查 `CountChildren`、`CountUsers`，有子组织或用户返回冲突；迁移节点时复核 `org_children` 角色看到的用户集合。
6. 用户与角色页面都调 `listOrgs`；若选择器失败，单独核对 `system_org` 读授权。

## 最小测试
- 从仓库根运行 `cd server && go test -v ./internal/modules/system/org ./api ./internal/app`，模块无单测时重点核对应用层集成用例是否实际执行。
- 构造三级树，只授权中间层及其后代，检查可见树根与原 `parent_id`；测试越界移动、移至根和挂到后代均失败。
- 依次用有子节点、有用户和无引用的叶子测试删除，再刷新用户组织选择器。

关联技能：[keel-user](../keel-user/SKILL.md)、[keel-role](../keel-role/SKILL.md)。
