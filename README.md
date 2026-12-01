# Keel · 龙骨后台

> 开箱即用的企业级中后台管理系统 —— 对人和 AI 都友好的控制平面。

[官网](https://dev-gale.github.io/keel/) · [框架指南](https://dev-gale.github.io/keel/guide/introduction/) · [界面预览](https://dev-gale.github.io/keel/preview/) · [更新日志](CHANGELOG.md)

Keel（龙骨）是一套完整的开源中后台框架：Go + PostgreSQL 的后端、Ant Design Pro 的前端，内置 RBAC 权限、统一审计、应用层加密，并原生支持 MCP / Agent Skills / llms.txt 三件套——AI Agent 可以像人一样登录、查数据、做巡检。

## 特性

- **DDD 四层模块化后端**：handler / service / repository / dto 分层，端口-适配器隔离，业务模块可独立演进
- **不透明双 Token 认证**：Access Token 仅内存、Refresh 走 HttpOnly Cookie，服务端哈希存储 + Redis 会话 + 轮换/重放检测，无 JWT
- **Casbin 内存 RBAC**：角色 → 菜单 → API 三级授权，策略热更新（outbox 可靠投递），每次请求按路由+方法校验
- **应用层请求响应加密**：ECDH-P256 临时协商 + AES-256-GCM 双向密钥，防内部链路明文（可选开关）
- **统一审计日志**：操作 / 登录 / 请求三类日志单表存储（`sys_logs`），按类型筛选，含 result/status_code 审计字段
- **安全会话治理**：security_version 版本号机制，改密 / 撤权 / 禁用租户即时失效旧令牌
- **AI 集成三件套**：
  - `GET /llms.txt` —— LLM 可发现的项目索引
  - `GET /api/v1/skills` —— 仓库自带 Agent 操作技能（SKILL.md）
  - `POST /mcp` —— 内置 MCP Server（Streamable HTTP，只读工具集），Claude Desktop 等客户端直连
- **可观测与运维**：OpenTelemetry + Prometheus 指标（含 20ms 达标率直方图）、健康检查、备份恢复演练脚本、golang-migrate 版本化迁移
- **完整功能模块**：用户 / 角色 / 菜单 / API / 组织 / 职位、字典（主从分栏）、文件（本地/七牛/腾讯 COS + ClamAV 扫描）、定时任务、审计日志

## 快速开始

### 1. 依赖

Go 1.27+ · Node.js 22+ · PostgreSQL（推荐 19）· Redis 8

### 2. 配置

```bash
cp .env.example .env
# 编辑 .env：所有口令/密钥字段默认留空，必须自行填写
#   AUTH_HASH_SECRET / ADMIN_PASSWORD / DATABASE_DSN 内密码 / REDIS_PASSWORD 等
```

`configs/` 目录中的 YAML 为本地默认配置，**敏感字段一律为空占位，通过环境变量注入**。

### 3. 启动

```bash
# 后端（自动执行数据库迁移 + 种子）
cd server && go run ./cmd/api -config ../configs/server.local.yaml

# 前端（另开终端）
cd frontend && npm install && npm run dev
# 打开 http://localhost:8000 ，默认管理员见 .env（ADMIN_USERNAME / ADMIN_PASSWORD）
```

或使用 Docker Compose 一键启动：

```bash
docker compose --env-file .env up -d
```

### 4. AI 接入（点开「AI 集成」菜单查看）

```bash
curl http://localhost:8080/llms.txt                # 项目索引
curl -H "Authorization: Bearer $TOKEN" \
     http://localhost:8080/api/v1/skills           # 官方操作技能
# MCP：POST /mcp（JSON-RPC 2.0），示例见管理端「AI 集成 → MCP Server」页面
```

## 目录结构

```
server/            Go 后端
  cmd/api          API 入口（cmd/migrate 独立迁移命令）
  internal/
    modules/       业务模块（system/* basic/* aiintegration）
    platform/      平台层（auth / authz / payload / database / observability ...）
    app/           装配与种子
  migrations/      版本化 SQL 迁移
frontend/          Umi Max + antd v6 管理端
skills/            Agent 操作技能（SKILL.md）
deploy/            compose 相关部署资产（nginx / prometheus / grafana / otel）
docs/              设计文档（部署注意事项 / AI 集成 / 延迟基线等）
```

## 文档

**完整文档在官网**：<https://dev-gale.github.io/keel/>

- [框架指南](https://dev-gale.github.io/keel/guide/introduction/)：架构设计与技术决策
- [参考文档](https://dev-gale.github.io/keel/docs/configuration/)：配置、API、迁移、MCP 等
- [界面预览](https://dev-gale.github.io/keel/preview/)：界面截图与本地启动

仓库内文档：

- [项目仓库](https://github.com/dev-gale/keel)
- [更新日志](CHANGELOG.md)：各版本变更与升级注意
- [发布与分支工作流](docs/release-workflow.md)：分支模型、版本号、GitHub 快照同步
- [部署注意事项](docs/deployment-notes.md)：环境变量总表、迁移说明、加密粘性路由、运维端点
- [AI 集成设计](docs/ai-integration-plan.md)：llms.txt / Skills / MCP 的接口契约
- [接口延迟基线](docs/latency-baseline.md)：20ms 目标与实测数据
- 运行中实例自带 `/llms.txt` 索引，可直接交给 AI 阅读

## 安全

请不要在 Issue 中披露漏洞，见 [SECURITY.md](SECURITY.md)。

## License

[MIT](LICENSE)
