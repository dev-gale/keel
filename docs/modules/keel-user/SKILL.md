---
name: keel-user
description: 修改 Keel 用户表单、组织归属、角色职位分配、账户状态或管理员安全操作时使用。
---
# 用户管理与会话撤销

## 追踪入口
- 从 `/system/users` 进入 `frontend/src/pages/system/user/index.tsx`，对照 `frontend/src/services/system/user.ts` 的 `listUsers`、`updateUser`、`resetUserMFA`。
- 沿 `server/internal/modules/system/user/routes.go` 找到 `handler.go` 同名方法，核对 `server/migrations/000016_single_instance_baseline.up.sql` 的菜单与接口绑定。

| 接口 | 处理方法 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/users` | `List` | `system_user` |
| `GET /api/v1/users/:id` | `Get` | `system_user` |
| `POST /api/v1/users` | `Create` | `system:user:create` |
| `PUT /api/v1/users/:id` | `Update` | `system:user:update` |
| `DELETE /api/v1/users/:id` | `Delete` | `system:user:delete` |
| `PUT /api/v1/users/:id/roles` | `AssignRoles` | `system:user:assign` |
| `PUT /api/v1/users/:id/status` | `SetStatus` | `system:user:assign` |
| `POST /api/v1/users/:id/reset-password` | `ResetPassword` | `system:user:assign` |
| `POST /api/v1/users/:id/revoke-sessions` | `RevokeSessions` | `system:user:assign` |
| `POST /api/v1/users/:id/mfa/reset` | `ResetMFA` | `system:user:assign` |

## 变更步骤与副作用
1. 列表按 `keyword`、`status`、`org_id` 排查；保留 `ScopeFilterFor` 和 `GetScoped`，用 `Service.decorate` 查关系回显。
2. 改 `dto.go` 的 `CreateInput`、`UpdateInput` 时区分省略关联字段与传空数组。页面会把未选值转成 `[]`，保存前核对是否意在清空。
3. 非全量范围创建必须指定可访问组织且不能带角色；更新不能改变角色集合。独立 `AssignRoles` 还须 `RequireAllDataScope`。
4. 在 `service.go` 的事务内校验并替换 `sys_user_roles`、`sys_user_positions`。角色变化撤销会话并调用 `EnqueueReload`，只改职位不触发这两项。
5. 保留 `sys_users` 未删除用户名、非空邮箱和非空手机的唯一性；禁止自删、自禁。更新本人且传入用户名也会撤销会话。
6. 重置密码先走 `ValidatePassword`，撤销原因为 `password_reset`；强制下线用 `administrator_revoked`，重置因子走 `s.mfa.ResetMFA`。

## 最小测试
- 从仓库根运行 `cd server && go test -v ./internal/modules/system/user ./api ./internal/app`，模块无单测时重点核对应用层集成用例是否实际执行。
- 用受限账号分别提交越界组织、变更角色和仅改昵称，验证前两者拒绝且无部分写入。
- 对同一用户依次省略、清空 `position_ids`，核对关系；换角色后验证旧会话失效并重新登录检查权限。

关联技能：[keel-role](../keel-role/SKILL.md)、[keel-org](../keel-org/SKILL.md)、[keel-position](../keel-position/SKILL.md)、[keel-options](../keel-options/SKILL.md)。
