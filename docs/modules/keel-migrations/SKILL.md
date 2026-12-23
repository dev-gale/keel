---
name: keel-migrations
description: 维护 Keel 的版本化 SQL 和增量升级时使用，定位 server/migrations/embed.go 并检查跨模块影响。
---

# 版本化 SQL 和增量升级

## 入口和契约

打开 `server/migrations/embed.go`。FS 只嵌入同目录 *.sql。沿 server/cmd/migrate、internal/platform/database 的 Migrate 核对执行路径；应用账号不跑 DDL。

## 修改步骤

先读 server/migrations/AGENTS.md，找目标分支最大版本，再创建同名 up/down。按依赖顺序处理数据、表与索引，合并时再次核对编号。若有菜单变动核实 sys_menu_apis，回滚不能误删用户后建关系。

## 最小验证

仓库根运行 `go -C server run ./cmd/check -migrations`。可加 `-base <目标分支>` 比较版本；该命令只查文件规则，不执行 SQL。另在专用空库执行 TestSingleInstanceBaseline 和增量升级回滚测试。

按需阅读：[database](../keel-database/SKILL.md)、[api](../keel-api/SKILL.md)、[backup](../keel-backup/SKILL.md)。
