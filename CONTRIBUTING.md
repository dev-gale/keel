# 贡献指南

感谢参与 Keel！以下是最小必要约定。

## 环境准备

- Go 1.27+、Node.js 22+、PostgreSQL 16+（推荐 19）、Redis 7+
- 复制 `.env.example` 为 `.env` 并填写本地值（所有口令字段默认留空，本地自定）
- 初始化与启动见 README「快速开始」

## 提交前检查

```bash
# 后端
cd server && gofmt -l . && go vet ./... && go test ./...
# 前端
cd frontend && npm run typecheck && npm run lint && npm run build
```

集成测试需要环境变量：`TEST_DATABASE_DSN`、`TEST_RUNTIME_DATABASE_DSN`、`TEST_REDIS_ADDR`（缺省时自动跳过）。

## 代码约定

- 后端 DDD 四层（handler/service/repository/dto），DTO 校验**手写 `Validate()`**，不使用 struct tag 反射验证器
- 数据库变更一律版本化 SQL 迁移（`server/migrations/`），禁止 AutoMigrate
- 不引入 JWT；认证为不透明双 Token（Access 内存 + Refresh HttpOnly Cookie）
- 前端遵循现有 antd v6 / pro-components 组件规范，公共组件优先复用 `src/components/`

## 提交信息

`<type>(<scope>): <summary>`，如 `fix(server): 修复会话撤销竞态`。一个提交只做一件事。

## 分支与发布

- `develop` 为日常集成分支，功能一律开 `feature/<topic>` 分支并 PR 回 `develop`
- 发版时从 `develop` 切 `release/<major>.<minor>`，只收修复，验收后合并进 `main` 并打 `vX.Y.Z` tag
- 发布前把 `frontend/package.json` 的 `version` 同步到新版本号，并在 [CHANGELOG.md](CHANGELOG.md) 补一条记录
- 紧急修复从 `main` 切 `hotfix/<topic>`，修完同时合并回 `main` 与 `develop`

完整流程、版本号规则与 GitHub 快照同步方法见 [docs/release-workflow.md](docs/release-workflow.md)。
