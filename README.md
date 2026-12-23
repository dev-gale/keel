# Keel · 龙骨后台

> 开箱即用的企业级中后台管理系统 —— 对人和 AI 都友好的控制平面。

[官网](https://keel.sorks.cn/) · [框架指南](https://keel.sorks.cn/guide/introduction/) · [界面预览](https://keel.sorks.cn/preview/) · [更新日志](CHANGELOG.md)

Keel（龙骨）是一套完整的开源中后台框架：Go + PostgreSQL 的后端、Ant Design Pro 的前端，内置 RBAC 权限、统一审计、应用层加密，并原生支持 MCP / Agent Skills / llms.txt 三件套——AI Agent 可以像人一样登录、查数据、做巡检。

## 使用 AI 开发

每次开始任务先读 [AGENTS.md](AGENTS.md) 的完整模块索引，再读 [对应模块文档](docs/modules/) 和[后端](server/AGENTS.md)、[前端](frontend/AGENTS.md)、[数据库](server/migrations/AGENTS.md)规范后再查源码。开发结束同步更新受影响模块文档。AI 运行文件只放根目录 `.agents/`，禁止提交。若工具不会自动加载仓库指令，先让它阅读根 AGENTS.md，再按索引打开相关模块即可。开发技能无需全局安装，与实例提供的操作技能相互独立。

## 特性

- **DDD 四层模块化后端**：handler / service / repository / dto 分层，端口-适配器隔离，业务模块可独立演进
- **不透明双 Token 认证**：Access Token 仅内存、Refresh 走 HttpOnly Cookie，服务端哈希存储 + Redis 会话 + 轮换/重放检测，无 JWT
- **Casbin 内存 RBAC**：角色 → 菜单 → API 三级授权，策略热更新（outbox 可靠投递），每次请求按路由+方法校验
- **应用层请求响应加密**：ECDH-P256 临时协商 + AES-256-GCM 双向密钥，保护 `/api/v1` 的业务请求与响应；不替代 HTTPS
- **统一审计日志**：操作 / 登录 / 请求三类日志单表存储（`sys_logs`），按类型筛选，含 result/status_code 审计字段
- **安全会话治理**：用户 `security_version` 与会话撤销机制，改密、撤权、禁用账号后旧会话失效；支持 MFA 与 OIDC
- **组织数据范围**：接口授权之外，按 `all`、`self`、`org`、`org_children`、`custom_org` 限制业务记录访问
- **AI 集成三件套**：
  - `GET /llms.txt` —— LLM 可发现的项目索引
  - `GET /api/v1/skills` —— 仓库自带 Agent 操作技能（SKILL.md）
  - `POST /mcp` —— 内置 MCP Server（Streamable HTTP，只读工具集），Claude Desktop 等客户端直连
- **可观测与运维**：OpenTelemetry + Prometheus 指标（含 20ms 达标率直方图）、健康检查、备份恢复演练脚本、golang-migrate 版本化迁移
- **完整功能模块**：用户 / 角色 / 菜单 / API / 组织 / 职位、字典（主从分栏）、文件（本地/七牛/腾讯 COS + ClamAV 扫描）、定时任务、审计日志

## 快速开始

当前版本使用 `000016_single_instance_baseline`。首次安装必须使用**新空 PostgreSQL 库**，并为新实例使用独立的 Redis、上传存储和凭据。不要对旧库执行新版迁移。

### 从源码运行

需要 Go 1.27.5+、Node.js 22+、PostgreSQL（推荐 19）和 Redis 8。按[部署说明](docs/deployment-notes.md)准备独立数据库角色。以下命令均从仓库根目录执行，Windows、macOS 和 Linux 无需 Make 或 Bash。

1. 仅在迁移终端设置 `MIGRATION_DATABASE_DSN`，执行 `go -C server run ./cmd/migrate`，完成后关闭该终端。
2. 在新终端设置最小权限 `DATABASE_DSN`、Redis 和其他运行配置，执行 `go -C server run ./cmd/api`。Go 不自动读取 `.env`，不要向 API 注入迁移、备份或管理凭据。
3. 前端另开终端，首次运行 `npm --prefix frontend ci`，再执行 `npm --prefix frontend run dev`。Windows PowerShell 若限制 npm.ps1，使用 `npm.cmd`。
4. 只校验迁移文件用 `go -C server run ./cmd/check -migrations`；完整检查用 `go -C server run ./cmd/check`。

### Docker Compose（可选）

复制 `.env.example` 为 `.env` 并填写所需配置。`docker compose up -d postgres redis` 仅启动依赖；本机运行 API 时使用映射到宿主机的端口。完整环境需要[另行提供前后端镜像](docs/deployment-notes.md)，仓库不包含打包流程。

### AI 接入

在实例入口访问 `/llms.txt` 查看公开索引；`/api/v1/skills` 需要 Bearer 授权和 payload v1 通道。`POST /mcp` 使用 JSON-RPC 2.0 和工具级授权，连接示例见管理端「AI 集成 → MCP Server」。

## 目录结构

```
server/            Go 后端
  cmd/api          API 入口（cmd/migrate 迁移，cmd/check 检查）
  internal/
    modules/       业务模块（system/* basic/* aiintegration）
    platform/      平台层（auth / authz / payload / database / observability ...）
    app/           装配与种子
  migrations/      版本化 SQL 迁移
frontend/          Umi Max + antd v6 管理端
skills/            Agent 操作技能（SKILL.md）
deploy/            服务器运维脚本及部署配置（nginx / prometheus / grafana / otel）
docs/modules/      模块开发规范（SKILL.md，不是运行时技能）
docs/              部署、发布与延迟基线
```

## 文档

**完整文档在官网**：<https://keel.sorks.cn/>

- [框架指南](https://keel.sorks.cn/guide/introduction/)：架构设计与技术决策
- [参考文档](https://keel.sorks.cn/docs/configuration/)：配置、API、迁移、MCP 等
- [界面预览](https://keel.sorks.cn/preview/)：界面截图与本地启动

仓库内文档：

- [项目仓库](https://github.com/dev-gale/keel)
- [更新日志](CHANGELOG.md)：各版本变更与升级注意
- [发布与分支工作流](docs/release-workflow.md)：分支模型、版本号、GitHub 快照同步
- [部署注意事项](docs/deployment-notes.md)：环境变量总表、迁移说明、加密粘性路由、运维端点
- [AI 集成指南](https://keel.sorks.cn/guide/ai/)：llms.txt / Skills / MCP 的接入方式
- [接口延迟基线](docs/latency-baseline.md)：20ms 目标与实测数据
- 运行中实例自带 `/llms.txt` 索引，可直接交给 AI 阅读

## 安全

请不要在 Issue 中披露漏洞，见 [SECURITY.md](SECURITY.md)。

## License

[MIT](LICENSE)
