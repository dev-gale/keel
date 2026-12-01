---
title: 部署与运维
description: 新空库的角色分离与独立迁移、Compose 与源码部署、nginx 反代、安全配置与备份恢复。
---

## 新实例的数据库与存储

当前基线为 `000016_single_instance_baseline`。首次部署需要独立的新空库、Redis、上传存储和密钥，不在旧库上升级或合并数据。自管环境先由数据库管理员创建新库与两个角色，示例库名为 `keel_single`：

| 变量 | 进程 | 要求 |
| --- | --- | --- |
| `MIGRATION_DATABASE_DSN` | 独立迁移命令 / 一次性 Compose `migration` 服务 | 例：`keel_migrator`，仅对新实例的目标库执行 DDL |
| `DATABASE_DSN` | API | 例：`keel_app`，只授予业务表读写和所需序列权限，不授予 DDL 或迁移状态表权限 |
| `REDIS_ADDR` / `REDIS_PASSWORD` | API | 指向新实例专用 Redis，生产使用认证和网络隔离 |
| `AUTH_HASH_SECRET` | API | 新生成的随机密钥，至少 32 字符 |
| `MFA_ENCRYPTION_KEY` | API | MFA 启用时必填，新随机串至少 32 字符 |
| `ADMIN_PASSWORD` | API | 初次初始化管理员，至少 12 位且满足复杂度 |
| `OPS_AUTH_TOKEN` | API | 指标/pprof 鉴权，至少 16 字符；非回环监听必填 |

迁移状态表与业务表分开授权；详细角色初始化、迁移 URL 和验证方法见[数据库迁移](/keel/docs/migrations/)。本地文件用独立 `storage.local_root`；对象存储用独立空间或前缀和最小权限凭据。不要挂载旧实例的卷或目录。

## Docker Compose（本地）

```bash
cp .env.example .env
# 按「快速开始」填入全部必需的数据库、应用和 Grafana 凭据
```

```bash
docker compose --env-file .env --profile full up -d --build
```

项目 `keel-single` 使用独立的网络和数据卷。PostgreSQL 就绪后，一次性迁移服务在 `keel_single` 执行迁移；API 等迁移成功且 Redis、ClamAV 就绪后启动。Web 容器在 <http://localhost:18081>，API 只对容器网络开放。Compose 的 PostgreSQL / Redis 仅绑定宿主回环地址（分别为 `55432` / `56379`）。ClamAV 首次准备病毒库可能较慢。

可选的 `observability` profile 包含 OpenTelemetry Collector、Tempo、Prometheus 与 Grafana。启用时可在相同项目使用 `--profile full --profile observability`；指标采集端要使用 API 对应的运维 token。在共享开发机启用前，也要确认这些可选服务的宿主端口没有与旧实例冲突。

## 从源码部署

在仓库根目录执行独立迁移（`NEW_DATABASE_MIGRATOR_URL` 是部署侧保存的迁移 URL）：

```bash
MIGRATION_DATABASE_DSN="$NEW_DATABASE_MIGRATOR_URL" make migrate-up
```

只有迁移成功后才启动新版 API。编译时在 `server/` 执行 `go build -trimpath -o keel-api ./cmd/api`。运行 `keel-api -config /etc/keel/server.yaml` 时，从运行环境注入 `DATABASE_DSN` 等应用配置，**不要注入** `MIGRATION_DATABASE_DSN`。启动时只执行引导种子（管理员、组织、职位、字典、任务等），不会执行 DDL。systemd 可用独立 `EnvironmentFile` 存放运行凭据，`TimeoutStopSec` 应大于 `app.shutdown_timeout`。

发布同一基线上的后续模块时，先备份并验证恢复，再在新版 API 接流量前以独立角色运行模块迁移。按同一套接口契约发布前后端；确认健康检查、普通角色的允许/拒绝权限及关键操作后再切流量。

## nginx 反向代理

仓库 `deploy/nginx.conf` 将 `/api/`、`/llms.txt`、`/mcp`、`/health/live` 和 `/health/ready` 转发给 Go API，其他应用页面可走 SPA fallback。自管代理应保留这些规则，特别是 `/llms.txt` 与 `/mcp` 两个精确根路径。转发 `/mcp` 时保留 `Authorization`、`Origin` 与 MCP 协议头，不把错误响应改写成 HTML。

- 通过 Web 入口请求 `/llms.txt` 应返回 Markdown。无令牌的 `POST /mcp` 可用来确认得到 Go 的鉴权错误，而不是 SPA 的 404 或 405；完整连接与工具授权见 [MCP Server](/keel/docs/mcp/)。
- 设置 `app.trusted_proxies` 只信任实际代理地址；否则审计与限流可能看到代理 IP。反代不要改写参与 payload AAD 的路径、查询或鉴权头。
- payload v1 的通道在处理握手的 API 进程内存中。单进程部署不需要跨进程亲和；如果自行用负载均衡，同一个 `key_id` 要一直到同一进程，不能按包含递增 `seq` 的完整 `X-Payload` 做哈希。进程重启或通道过期后，客户端收到 428 应重新握手。详见[应用层加密](/keel/guide/payload/)。

## 生产配置与运维端点

`APP_ENV=production` 时，配置要使用非示例密钥、`AUTH_COOKIE_SECURE=true`、启用 ClamAV 文件扫描，且 CORS 不允许 `*`；MFA 启用时要求超管绑定，OIDC 启用时相关地址必须为 HTTPS。保留 `ADMIN_PASSWORD` 供启动校验，修改它不会重置已存在的管理员。详见[配置项参考](/keel/docs/configuration/)。

`/metrics` 与 pprof 独立监听。配置 `OPS_AUTH_TOKEN` 时须带 `Authorization: Bearer <token>`；不配时只放行回环来源。非回环监听必须配 token，生产保持 pprof 关闭。不要把运维监听器暴露在公网上。

## 备份与恢复

只备份和恢复**当前基线实例**的数据。`make backup` 使用仅供备份进程的 `BACKUP_DATABASE_DSN`，需要读取业务数据和独立 schema 的迁移状态。归档只包含数据库内容，上传目录或对象存储另行备份。

用 `VERIFY_ADMIN_DSN` 和 `make verify-restore FILE=...` 在隔离临时库验证校验和、迁移版本和关键表。真实恢复时，`RESTORE_DATABASE_DSN` 指向另一个已创建角色与 schema、但尚未迁移的空库；不要预跑基线，也不要指向旧库或现有实例。恢复后重新检查只读业务查询、文件可读性与服务就绪状态。操作细节见[脚本与命令](/keel/docs/scripts/)。
