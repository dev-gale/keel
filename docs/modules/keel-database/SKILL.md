---
name: keel-database
description: 修改或排查 Keel 的PostgreSQL 连接池与仓储错误时使用，定位 Open 及关联测试。
---

# PostgreSQL 连接池与仓储错误

从仓库根定位 `server/internal/platform/database/database.go`，先查 `Open`。只核实本次变更涉及的分支。

## 调用链与边界

配置由 server/internal/config/config.go 解析。Open 创建 GORM PostgreSQL 连接、配置池并 Ping；sqlLogger 开启参数化日志。Migrate 是另一条独立路径。

## 修改要点

连接寿命含抖动，不要在每次请求中新开池；仓储用请求上下文，对照 helpers.go 的 DBError、ValidateIDs 处理不存在、冲突及引用集合。事务内必须复用同一连接。

## 验证

从仓库根运行 `cd server && go test ./internal/platform/database ./internal/app`。用专用测试库检验重复键、空集合、事务回滚和连接失败。只有编译通过不代表连接验证成功。

相关：[uow](../keel-uow/SKILL.md)、[migrations](../keel-migrations/SKILL.md)、[observability](../keel-observability/SKILL.md)。集成环境要求见[贡献指南](../../../CONTRIBUTING.md)。
