# 贡献指南

感谢参与 Keel！以下是最小必要约定。

## 环境准备

- Go 1.27.5+、Node.js 22+、PostgreSQL 16+（推荐 19）、Redis 7+
- 复制 `.env.example` 为 `.env` 并填写本地值（所有口令字段默认留空，本地自定）
- 初始化与启动见 README「快速开始」

## 提交前检查

先执行 `npm --prefix frontend ci` 安装依赖，再从仓库根运行 `go -C server run ./cmd/check`，依次检查迁移、Go 格式、vet、测试、govulncheck 和前端测试、类型、lint。首次运行 govulncheck 需要网络。可加 `-base <目标分支>` 检查新增迁移版本。

集成测试需要独立的 PostgreSQL 和 Redis。用 `TEST_DATABASE_DSN` 指定可建临时库的测试连接，用 `TEST_REDIS_ADDR` 指定专用 Redis；不要使用开发或生产实例。缺少相应环境变量的用例会跳过。

## 代码约定

- 后端 DDD 四层（handler/service/repository/dto），DTO 校验**手写 `Validate()`**，不使用 struct tag 反射验证器
- 数据库变更一律版本化 SQL 迁移（`server/migrations/`），禁止 AutoMigrate
- 不引入 JWT；认证为不透明双 Token（Access 内存 + Refresh HttpOnly Cookie）
- 前端遵循现有 antd v6 / pro-components 组件规范，公共组件优先复用 `src/components/`

## 模块协作

- 普通业务变更在所属模块目录内完成：后端维护 DTO、仓储、服务、路由和模块测试；前端维护对应页面、请求与类型。公共请求传输和会话协议不放模块逻辑。
- 给现有模块加普通业务接口，不改 `app.Run`。新增模块只改所属域的显式装配入口；顶层装配、鉴权分组或共享中间件改变时，由相关维护者共同评审。
- 新增菜单、API 和授权关系时，随功能提交独立的 SQL up/down 迁移，不改已冻结的基线。同一编号只有一对文件；合并负责人按目标分支的合入顺序协调编号。新增迁移的编号必须大于目标分支的最大版本。
- API 定义写在对应的 OpenAPI 模块片段里。改动公共接口（例如角色或职位选项）时，请同时验证依赖它的页面与角色授权；单独检查路由存在并不能证明角色有权调用。

合入前，把 `<目标分支>` 换成最新的目标分支引用，运行 `go -C server run ./cmd/check -migrations -base <目标分支>` 检查编号和配对。不传引用时只检查当前工作树的命名和配对。

## 提交信息

`<type>(<scope>): <summary>`，如 `fix(server): 修复会话撤销竞态`。一个提交只做一件事。

## 分支与发布

- `develop` 为日常集成分支，功能一律开 `feature/<topic>` 分支并 PR 回 `develop`
- 发版时从 `develop` 切 `release/<major>.<minor>`，只收修复，验收后合并进 `main` 并打 `vX.Y.Z` tag
- 发布前把 `frontend/package.json` 的 `version` 同步到新版本号，并在 [CHANGELOG.md](CHANGELOG.md) 补一条记录
- 紧急修复从 `main` 切 `hotfix/<topic>`，修完同时合并回 `main` 与 `develop`

完整流程、版本号规则与 GitHub 快照同步方法见 [docs/release-workflow.md](docs/release-workflow.md)。
