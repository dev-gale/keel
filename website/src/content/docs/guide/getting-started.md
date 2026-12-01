---
title: 快速开始
description: 从零启动 Keel：依赖、环境变量、Docker Compose 与源码两种方式、默认账号与验证步骤。
---

## 依赖

| 组件 | 版本 | 说明 |
| --- | --- | --- |
| Go | 1.27+ | `server/go.mod` 声明 `go 1.27.4` |
| Node.js | 22+ | 前端构建；`frontend/package.json` 要求 engines >= 20 |
| PostgreSQL | 19（推荐） | 需可创建角色；启用 RLS |
| Redis | 8 | 会话缓存、权限版本、字典缓存 |

源码方式启动时需要本机已有 PostgreSQL 与 Redis；Compose 方式会一起拉起。

## 一、环境变量

```bash
cp .env.example .env
```

`.env.example` 中所有口令字段默认为空，**必须自行填写**。以下三项缺失会直接启动失败：

```bash
# HMAC 密钥，≥32 字符，用于 token 哈希与验证码签名
AUTH_HASH_SECRET=$(openssl rand -hex 32)

# 初始管理员口令，≥12 位且满足复杂度；仅在管理员账号不存在时使用
ADMIN_PASSWORD=

# 数据库 DSN（口令随 DSN 一起，不要提交真实值）
DATABASE_DSN=postgres://<user>:<password>@127.0.0.1:5432/keel?sslmode=disable
```

启用多租户生产部署时还需要 `RUNTIME_DATABASE_DSN`（RLS 运行角色）与 `RUNTIME_DB_PASSWORD`：

```bash
RUNTIME_DATABASE_DSN=postgres://keel_runtime:<password>@postgres:5432/keel?sslmode=disable
```

规则由 `server/internal/config/config.go` 强制：`auth.hash_secret` 少于 32 字符、
`features.tenant_enabled=true` 且 `app.env=production` 但缺少 `runtime_dsn`，都会在 `Validate` 阶段报错退出。

其余常用变量见 [部署与运维](/keel/guide/deploy/)。

## 二、Docker Compose 启动

```bash
docker compose --env-file .env up -d
```

默认拉起 `postgres`（5432）与 `redis`（6379）。完整栈在 `full` profile 下：

```bash
docker compose --env-file .env --profile full up -d
```

`full` 额外包含：

- `server`：Go 后端，暴露 8080
- `web`：nginx + 前端静态资源，暴露 8081
- `clamav`：文件扫描引擎，首次启动需下载病毒库（`start_period: 5m`）

PostgreSQL 容器会在初始化时执行 `deploy/postgres-init.sh`，创建 `keel_runtime` 角色
（`NOSUPERUSER NOBYPASSRLS`）并授予表与序列权限——这是 RLS 生效的前提。

可观测性栈在 `observability` profile 下：

```bash
docker compose --env-file .env --profile observability up -d
# otel-collector :4317/:4318，tempo :3200，prometheus :9091，grafana :3000
```

## 三、源码启动

后端与前端分两个终端。

```bash
# 终端 1：后端
cd server
go run ./cmd/api -config ../configs/server.local.yaml
```

后端启动时会依次完成：读取配置与环境变量 → 建立租户感知连接池 → 自动执行数据库迁移 →
连接 Redis → 初始化认证 / 授权 / 审计 / 字典服务 → 执行种子 → 启动授权 watcher 与任务调度器 →
监听 `:8080`。

```bash
# 终端 2：前端
cd frontend
npm install
npm run dev
```

前端开发服务器在 `http://localhost:8000`，并将 `/api/`、`/llms.txt`、`/mcp` 代理到
`http://127.0.0.1:8080`（见 `frontend/config/proxy.ts`）。

也可以用 Makefile：

```bash
make dev-server   # 等价于 cd server && go run ./cmd/api -config ../configs/server.local.yaml
make dev-web
```

### 只跑迁移

启动时迁移是自动的，也可以独立执行：

```bash
cd server && go run ./cmd/migrate -config ../configs/server.local.yaml
```

## 四、默认账号

管理员由种子创建，取值来自 `ADMIN_USERNAME` / `ADMIN_PASSWORD`，
默认租户 `code` 为 `default`，绑定 `super_admin` 角色与 `headquarters` 组织。

- 用户名：`admin`（`ADMIN_USERNAME` 未设置时）
- 密码：`ADMIN_PASSWORD` 的值

首次登录时如果启用了 MFA（`MFA_ENABLED=true` 为默认），会进入绑定流程，
需要 `MFA_ENCRYPTION_KEY`（≥32 字符）已配置，否则启动即失败。

## 五、验证

**1. 健康检查**

```bash
curl -s http://localhost:8080/health/live
# {"status":"ok"}

curl -s http://localhost:8080/health/ready
# {"postgres":true,"redis":true,"status":"ok"}
```

`/health/ready` 在依赖不可用时返回 503，并在响应体中指明是 `postgres` 还是 `redis` 为 `false`。

**2. llms.txt 索引**

```bash
curl -s http://localhost:8080/llms.txt | head -20
```

这是一个公开路由，返回 Markdown，列出文档链接、公开接口与按模块分组的鉴权接口清单。

**3. 登录**

`/api/v1/*` 默认启用应用层加密（payload v1），因此业务接口不能直接用 curl 打明文。
调试方法见 [应用层加密](/keel/guide/payload/) 的"调试方法"一节。

用浏览器登录是最快的验证路径：打开 `http://localhost:8000`，用管理员账号登录，
能看到顶部四个一级菜单（工作台 / 系统管理 / 基础设施 / AI 集成）即表示
后端路由注册、Casbin 策略加载、菜单下发给前端三项都正常。

**4. 授权策略已加载**

登录后访问"系统管理 → 用户管理"。若返回 403 而账号是 `super_admin`，
说明 `seed` 或 `authz.Start` 失败——两者都在启动日志里打点，可据此定位。

**5. 审计已落库**

```sql
SELECT type, count(*) FROM sys_logs GROUP BY type;
```

正常应能看到 `request` 行。`operation` 行仅在发生写操作后出现，`login` 行在登录后出现。

## 常见启动失败

| 现象 | 原因 |
| --- | --- |
| `auth.hash_secret must contain at least 32 characters` | `AUTH_HASH_SECRET` 缺失或过短 |
| `database.runtime_dsn is required for multi-tenant production` | `APP_ENV=production` 且启用租户但未配 `RUNTIME_DATABASE_DSN` |
| `admin.password is required to initialize the admin account` | 首次启动未提供 `ADMIN_PASSWORD` |
| `protected route GET /api/v1/xxx is not registered in sys_apis` | 新路由未登记到 API 注册表，见 [新增一个业务模块](/keel/guide/add-module/) |
| `metrics ... binds a non-loopback interface` | 运维端点监听非回环地址但未设置 `OPS_AUTH_TOKEN` |
