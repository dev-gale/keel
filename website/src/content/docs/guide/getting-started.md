---
title: 快速开始
description: 用 Docker Compose 或源码启动 Keel 单实例，在独立空库上完成迁移、登录和验证。
sidebar:
  order: 0
---

当前版本采用单实例部署，首次安装必须使用**新建的空 PostgreSQL 数据库**。不要将新版命令指向旧库，也不要挂载旧 Redis、上传目录或卷；旧数据保持不动。

## 一、使用 Docker Compose

在新实例工作目录的仓库根部复制环境变量模板；若此处已有旧实例的 `.env`，另选目录，不要覆盖：

```bash
cp .env.example .env
```

编辑 `.env`，为新实例填写 `POSTGRES_PASSWORD`、`MIGRATION_DB_PASSWORD`、`APP_DB_PASSWORD`、`AUTH_HASH_SECRET`、`MFA_ENCRYPTION_KEY`、`OPS_AUTH_TOKEN` 和 `ADMIN_PASSWORD`。HMAC 与 MFA 密钥各用新的随机串（至少 32 字符）；运维 token 至少 16 字符。数据库口令可用 `openssl rand -hex 24` 分别生成，以免在连接 URL 中需要额外转义。初始管理员口令至少 12 位并满足复杂度要求。另填 `GRAFANA_ADMIN_PASSWORD` 供 Compose 配置解析；启用 Grafana 时使用独立强口令。不提交 `.env`，也不复制旧实例的凭据。

```bash
docker compose --env-file .env --profile full up -d --build
```

这条命令使用独立的 `keel-single` Compose 项目及其卷。全新 PostgreSQL 实例初始化 `keel_single` 和两个角色：一次性 `migration` 服务用 `keel_migrator` 执行 `000016_single_instance_baseline`；迁移成功后，API 只用 `keel_app` 连接并运行引导种子，不执行 DDL。`full` 包含 Web、API 和 ClamAV；文件扫描服务首次准备病毒库可能较慢。

打开 <http://localhost:18081>。Compose 下以 Web 入口访问 API，后端不直接发布到宿主机。可选可观测性栈见[部署与运维](/keel/guide/deploy/)。

## 二、从源码启动

需要 Go 1.27+、Node.js 22+、PostgreSQL（推荐 19）和 Redis 8。可使用自己的全新 PostgreSQL / Redis 实例，或只起 Compose 的依赖：

```bash
docker compose --env-file .env up -d postgres redis
```

使用自管数据库时，先让数据库管理员创建新空库和独立的 DDL / 应用角色，权限和迁移状态表配置见[数据库迁移](/keel/docs/migrations/)。使用 Compose 依赖时，PostgreSQL 和 Redis 的宿主回环端口分别为 `55432` 和 `56379`。如果上传用本地存储，把 `storage.local_root` 配到新实例独占的目录，不沿用旧目录；已有源码实例还应使用不同的后端和前端监听地址，并同步开发代理和 CORS。

**先迁移，再启动。** 以下连接串为 Compose 依赖示例；把 `REPLACE_WITH_*` 换成 URL 编码后的对应口令。迁移连接串只给这一条命令：

```bash
MIGRATION_DATABASE_DSN='postgres://keel_migrator:REPLACE_WITH_MIGRATOR_PASSWORD@127.0.0.1:55432/keel_single?sslmode=disable&x-migrations-table=%22keel_migrations%22.%22schema_migrations%22&x-migrations-table-quoted=true' make migrate-up
```

在 API 终端注入 `AUTH_HASH_SECRET`、`ADMIN_PASSWORD`，按配置注入 `MFA_ENCRYPTION_KEY` 等所需变量，再运行：

```bash
DATABASE_DSN='postgres://keel_app:REPLACE_WITH_APP_PASSWORD@127.0.0.1:55432/keel_single?sslmode=disable' \
REDIS_ADDR=127.0.0.1:56379 make dev-server
```

另开终端运行前端：

```bash
cd frontend
npm ci
npm run dev
```

源码默认入口为 <http://localhost:8000>。开发代理将 `/api/`、`/llms.txt` 和 `/mcp` 转发给 `frontend/config/proxy.ts` 指定的 Go API；如调整 API 监听端口，也要同步代理目标。运行 Go 服务时不要注入迁移凭据。

## 三、登录与验证

用 `ADMIN_PASSWORD` 登录；Compose 的用户名为 `admin`，源码运行可通过 `ADMIN_USERNAME` 覆盖。引导种子给该账号分配 `super_admin` 角色；重启不会用环境变量重置已有管理员密码。若启用了 MFA，按页面提示验证或绑定。

```bash
# Compose 使用 Web 入口；源码方式将 BASE_URL 换成 Go API 的地址
BASE_URL=http://localhost:18081
curl -fsS "$BASE_URL/health/live"
curl -fsS "$BASE_URL/health/ready"
curl -fsS "$BASE_URL/llms.txt"
```

- `/health/ready` 在 PostgreSQL 和 Redis 均可用时返回 200；依赖不健康时返回 503。`/llms.txt` 应返回 Markdown，而不是 SPA 首页。
- 登录后打开「系统管理 → 用户管理」。再用普通角色验证未授权接口返回 403，授予菜单及 API 权限后才能访问；组织数据范围还会限制该角色可读写的记录。
- 在「系统管理 → 日志管理」检查 `login` 和 `request` 记录。执行获准的写操作后还能看到 `operation` 记录。
- `/api/v1/*` 通常需要 [payload v1 加密通道](/keel/guide/payload/)；`/mcp` 使用 Bearer 和[工具级授权](/keel/docs/mcp/)，不是明文 REST 调试入口。

如果首次启动提示缺少业务表或 API 注册项，不要给运行角色补 DDL 权限。确认迁移成功且两个 DSN 指向同一个新库。更多故障见[常见问题](/keel/docs/faq/)。
