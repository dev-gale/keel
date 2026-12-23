---
name: keel-dictionary
description: 修改 Keel 字典主从表、按编码读取、缓存失效或字典项筛选时使用。
---
# 字典类型、字典项与缓存

## 追踪入口
- 从 `/infrastructure/dictionaries` 进入 `frontend/src/pages/infrastructure/dictionary/index.tsx`，对照 `frontend/src/services/infrastructure/dictionary.ts` 的 `listDictItems`、`saveDictType`、`saveDictItem`。
- 沿 `server/internal/modules/basic/dictionary/routes.go` 找到 `handler.go` 同名方法，核对 `server/migrations/000016_single_instance_baseline.up.sql` 的菜单与接口绑定。

| 接口 | 处理方法 | 基线菜单或按钮权限 |
|---|---|---|
| `GET /api/v1/dict-types` | `ListTypes` | `infra_dictionary` |
| `POST /api/v1/dict-types` | `CreateType` | `infrastructure:dict:type:create` |
| `PUT /api/v1/dict-types/:id` | `UpdateType` | `infrastructure:dict:type:update` |
| `DELETE /api/v1/dict-types/:id` | `DeleteType` | `infrastructure:dict:type:delete` |
| `GET /api/v1/dict-items` | `ListItems` | `infra_dictionary` |
| `POST /api/v1/dict-items` | `CreateItem` | `infrastructure:dict:item:create` |
| `PUT /api/v1/dict-items/:id` | `UpdateItem` | `infrastructure:dict:item:update` |
| `DELETE /api/v1/dict-items/:id` | `DeleteItem` | `infrastructure:dict:item:delete` |
| `GET /api/v1/dicts/:code` | `GetByCode` | `infra_dictionary` |

## 变更步骤与副作用
1. 切换类型时核对 `activeType.id` 和 `dict_type_id`。`ListItems` 读取类型 ID 与分页；增加标签、值或状态过滤须贯通处理器、过滤结构和 `gorm_repository.go`，不能只传页面参数。
2. `dto.go` 要求类型编码、名称及项标签、值非空且各不超过 100 字符，颜色最多 32 字符。未删除类型按 `code` 唯一，项按 `dict_type_id`、`value` 联合唯一。
3. 新建或编辑项经 `GetForUpdate` 锁定目标类型；删除 `sys_dict_types` 前检查 `sys_dict_items`，仍有项则冲突。
4. 所有变更走 `service.go` 的 `write`，事务中入队失效事件，`uow.AfterCommit` 再尝试失效；保留 `HandleInvalidate` 和 `redis_cache.go` 的版本机制。
5. `EnabledByCode` 只读启用且未删除的类型与项，按 `sort`、`id` 排序。缓存期限 10 分钟；事务内或 `bypass_cache=true` 时直接查库。

## 最小测试
- 从仓库根运行 `cd server && go test -v ./internal/modules/basic/dictionary ./api ./internal/app`，模块无单测时重点核对应用层集成用例是否实际执行。
- 跨类型创建相同值应成功，同类型重复应失败；删除非空类型应冲突。用仅有类型写权限的账号验证不能编辑项。
- 预热编码查询后停用一项，对比正常读取与绕缓存结果；模拟事务回滚，确认旧数据未被替换。

关联技能：[keel-menu](../keel-menu/SKILL.md)、[keel-api](../keel-api/SKILL.md)、[keel-outbox](../keel-outbox/SKILL.md)、[keel-redis](../keel-redis/SKILL.md)。
