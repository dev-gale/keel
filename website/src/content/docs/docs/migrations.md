---
title: 数据库迁移
description: 单实例空库基线、独立迁移命令、角色权限和新增模块的版本化 SQL 约定。
---

## 当前基线

当前活跃迁移链从 `000016_single_instance_baseline` 开始。首次安装只对**明确指定的新空 PostgreSQL 库**运行迁移。旧库保持不动，新版不支持在旧库上原地升级。旧版本的迁移与发布说明请查看对应 Git 标签。

基线一次性创建业务表、约束与索引，并按自然键写入初始 API、菜单和菜单-API 关联。API 启动只做应用引导（例如创建初始管理员和补齐其角色的菜单授权），不执行迁移，也不会重建软删除的菜单。基线不会导入或合并外部数据。

## 独立执行

| 进程 | 连接配置 | 权限 |
| --- | --- | --- |
| `make migrate-up` / Compose 一次性 `migration` 服务 | `MIGRATION_DATABASE_DSN`（如 `keel_migrator`） | 在新库执行 DDL 和迁移 SQL，拥有迁移状态表 |
| API | `DATABASE_DSN`（如 `keel_app`） | 可连接业务库、访问业务 schema，具备所需表的读写及序列使用权限；不是库或表的所有者，不应有建表、改表或写迁移状态的权限 |

在仓库根目录执行：

```bash
MIGRATION_DATABASE_DSN="$NEW_DATABASE_MIGRATOR_URL" make migrate-up
```

`NEW_DATABASE_MIGRATOR_URL` 是示例变量，须替换成从密钥配置拿到的 PostgreSQL URL；数据库名必须写在 URL 路径中，不能用查询参数替代。`make migrate-up` 不读取服务器 YAML，不从 `DATABASE_DSN` 回退取值。迁移成功后，再用仅含运行凭据的环境启动 API。Compose 会将两套凭据分别提供给两个进程。

Compose 将迁移状态存到 `keel_migrations.schema_migrations`，与业务表的授权分开。自管 PostgreSQL 可参照 `deploy/postgres-init.sh`：在**新空库**中授予迁移角色 DDL，提前创建由迁移角色拥有的 `keel_migrations` schema；将业务 schema 的默认表和序列权限授给运行角色，不授予该角色迁移 schema 权限。迁移 URL 选择此状态表的参数见[快速开始](/keel/guide/getting-started/)。同一新库的后续迁移应沿用这套配置，以免在另一 schema 误建一份迁移记录。

## 查看结果与处理失败

- 使用迁移角色的普通 PostgreSQL 客户端连接（去掉仅供 golang-migrate 使用的 `x-migrations-*` 参数）。在 Compose 的状态表布局下运行 `SELECT version, dirty FROM keel_migrations.schema_migrations;`。仅含基线时预期为 `16`、`false`。
- 在这套新库上用原配置重跑 up，已成功的版本不会重复应用。`dirty=true` 表示迁移中断或失败；应停止发布，核对授权、目标和失败版本，而不是直接改标记。首次安装若没有任何需保留的数据，可以修正问题后另建隔离的空库重新验证，旧库不动。
- 基线的 down 会删除基线创建的表和其中的数据，不是应用回退方式。后续模块的 down 应明确数据损失和依赖；不要把版本号回退当成恢复备份。常规命令只提供 up。

## 新增模块迁移

1. 冻结 `000016_single_instance_baseline.{up,down}.sql`；模块的新迁移由 `000017` 起按合并顺序分配，先核对目标分支的最大编号。文件名示例：`000017_announcements.up.sql` 与 `000017_announcements.down.sql`。
2. 在同一对迁移中维护模块 schema 与其 API、菜单、菜单-API 关联。API 以方法和 Gin 路由模板定位，菜单按 `code` 定位，不写死业务主键。用 `BEGIN` / `COMMIT` 包住同一版本的相关变更，并保留外键、唯一性及软删语义。不向基线或启动种子追加模块注册。
3. 运行 `./scripts/check-migrations.sh <目标分支>` 检查编号、配对和新增版本是否递增。在**当前单实例基线创建的隔离测试库**验证基线及模块迁移；启动新版 API 验证路由登记，再用普通角色验证菜单、API 授权与数据范围。

同一新基线上的后续模块发布应先验证备份，再在 API 启动前安排独立迁移，前后端按同一套接口契约发布。示例见[新增一个业务模块](/keel/guide/add-module/)。
