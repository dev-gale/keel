---
name: keel-assembly
description: 维护 Keel 的应用装配、路由和种子时使用，定位 server/internal/app/router.go 并检查跨模块影响。
---

# 应用装配、路由和种子

## 入口和契约

打开 `server/internal/app/router.go`。从 cmd/api 的 main 进入 app.Run。buildRouter 中公开入口、账户路由和 protected 业务组的注册顺序不同；wrapRouter 再套下载路径和指标。

## 修改步骤

在 system.go 或 basic.go 注册业务模块；新增后台服务还需在 app.go 管理启动和关闭。seed.go 的 seed 在事务内负责管理员、超管菜单、字典和任务初始化，不是 DDL。新增菜单和接口使用独立迁移。

## 最小验证

仓库根运行 `cd server && go test ./internal/app`。查 verifyRouteRegistry 和 router_contract_test.go，确认生产路由基线只随真实契约变更；从普通角色再验证授权。

按需阅读：[openapi](../keel-openapi/SKILL.md)、[migrations](../keel-migrations/SKILL.md)、[middleware](../keel-middleware/SKILL.md)。
