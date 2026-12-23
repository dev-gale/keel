---
name: keel-position
description: 修改 Keel 职位编码、排序、状态、用户职位回显或删除冲突处理时使用。
---
# 职位维护与用户引用

## 追踪入口
- 从 `/system/positions` 进入 `frontend/src/pages/system/position/index.tsx`，对照 `frontend/src/services/system/position.ts` 的 `listPositions`、`savePosition`、`listPositionOptions`。
- 沿 `server/internal/modules/system/position/routes.go` 找到 `handler.go` 同名方法，核对 `server/migrations/000016_single_instance_baseline.up.sql` 的菜单与接口绑定。

| 接口 | 处理方法 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/positions` | `List` | `system_position` |
| `GET /api/v1/positions/options` | `Options` | `system:user:create`、`system:user:update`、`system_position` |
| `POST /api/v1/positions` | `Create` | `system:position:create` |
| `PUT /api/v1/positions/:id` | `Update` | `system:position:update` |
| `DELETE /api/v1/positions/:id` | `Delete` | `system:position:delete` |

## 变更步骤与副作用
1. 在 `dto.go` 对齐 `Input.Normalize` 与 `Input.Validate`。编码匹配 `^[a-z][a-z0-9_:.-]{1,99}$`，名称不能为空，未删除的 `sys_positions.code` 唯一。
2. 在 `gorm_repository.go` 保持列表按 `sort`、`id` 升序；关键词匹配编码或名称，状态单独过滤。更改排序时同步 `Options`。
3. 写入口要求 `RequireAllDataScope`。用户新建和编辑按钮也绑定选项接口，不要为加载下拉框额外授予职位写权限。
4. 在 `frontend/src/pages/system/user/index.tsx` 核对 `loadPositionOptions` 传入的已选 ID；默认搜索只含启用职位，按 ID 可回显禁用项。
5. 停用不清除 `sys_user_positions`。`service.go` 的 `Delete` 先调用 `CountAssignments`，被引用时返回冲突，需从用户处解除关联。

## 最小测试
- 从仓库根运行 `cd server && go test -v ./internal/modules/system/position ./api ./internal/app`，模块无单测时重点核对应用层集成用例是否实际执行。
- 用同排序的两个职位验证列表与选项顺序，提交重复编码和单字符编码应失败。
- 给用户关联职位后停用，核对新建候选与编辑回显；删除应冲突，解除关联再删应成功。

关联技能：[keel-user](../keel-user/SKILL.md)、[keel-options](../keel-options/SKILL.md)。
