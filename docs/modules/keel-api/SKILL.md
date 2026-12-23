---
name: keel-api
description: 修改 Keel 接口资源登记、方法路径校验、菜单选项或权限策略刷新时使用。
---
# API 资源与策略重载

## 追踪入口
- 从 `/system/apis` 进入 `frontend/src/pages/system/api/index.tsx`，对照 `frontend/src/services/system/api.ts` 的 `listAPIs`、`saveAPI`、`deleteAPI`。
- 沿 `server/internal/modules/system/api/routes.go` 找到 `handler.go` 同名方法，核对 `server/migrations/000016_single_instance_baseline.up.sql` 的菜单与接口绑定。

| 接口 | 处理方法 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/apis` | `List` | `system_api` |
| `GET /api/v1/apis/options` | `Options` | `system:role:menus`、`system:menu:create`、`system:menu:update`、`system_api` |
| `POST /api/v1/apis` | `Create` | `system:api:create` |
| `PUT /api/v1/apis/:id` | `Update` | `system:api:update` |
| `DELETE /api/v1/apis/:id` | `Delete` | `system:api:delete` |

## 变更步骤与副作用
1. 区分 Gin 路由与 `sys_apis` 资源。登记记录不会创建处理方法；比对目标模块 `routes.go` 中的方法和带 `:id` 的路径模板。
2. 改 `dto.go` 的 `APIInput.Normalize` 时保留非空名称、`/api/v1/` 前缀以及 `GET`、`POST`、`PUT`、`PATCH`、`DELETE` 白名单。
3. 三个写入口都要求 `RequireAllDataScope`。未删除记录按 `method`、`path` 联合唯一，修改已有记录会影响引用该 ID 的菜单。
4. 查询改 `gorm_repository.go`：关键词匹配 `path`、`name`、`group_name`；完整列表另有方法和状态过滤，选项只投影简要字段。
5. 删除在事务内经 `DeleteLinks` 清 `sys_menu_apis` 再删资源。增删改落库后由 `service.go` 同步 `Reload(ctx, true)`，失败返回 500，重试前先查库。

## 最小测试
- 从仓库根运行 `cd server && go test -v ./internal/modules/system/api ./api ./internal/app`，模块无单测时重点核对应用层集成用例是否实际执行。
- 分别提交同路径不同方法、重复组合及无版本前缀路径，验证只有第一种可并存；受限范围账号不能写入。
- 绑定测试菜单后删除资源，检查链接消失和策略刷新；模拟重载失败，核实返回错误与数据库实际状态。

关联技能：[keel-menu](../keel-menu/SKILL.md)、[keel-role](../keel-role/SKILL.md)、[keel-options](../keel-options/SKILL.md)。
