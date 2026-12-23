# 部署注意事项

## 新实例与凭据隔离

当前基线是 `000016_single_instance_baseline`，首次安装必须使用独立的新空 PostgreSQL 库。不将新版连接到旧库，不复用旧 Redis、上传目录、对象存储前缀、Compose 卷或初始密钥。不执行旧库检查或数据转换。

| 凭据 | 提供给谁 | 权限 |
| --- | --- | --- |
| `MIGRATION_DATABASE_DSN` | `go -C server run ./cmd/migrate` 或一次性 Compose `migration` 服务 | 在新库 `keel_single` 执行 DDL，通常为 `keel_migrator` |
| `DATABASE_DSN` | API 进程 | `keel_app` 或等效账户，只持有业务所需访问、表读写与序列权限；非数据库或业务对象所有者，无 DDL 权限 |

自管 PostgreSQL 参照 `deploy/postgres-init.sh` 创建新库、迁移角色及运行角色。Compose 将迁移状态放在 `keel_migrations.schema_migrations`，不对运行角色授予访问权限。在迁移进程使用 URL 明示新库库名，并用与初始化一致的状态表配置。API 不读取迁移凭据，也不执行迁移。

```bash
# 在仓库根目录，NEW_DATABASE_MIGRATOR_URL 由运维密钥配置提供
MIGRATION_DATABASE_DSN="$NEW_DATABASE_MIGRATOR_URL" go -C server run ./cmd/migrate
```

迁移成功后再注入运行环境并启动 API。仅含基线时，检查状态表应为 `version=16`、`dirty=false`；后续模块迁移从 `000017` 起，使用同一套新库连接及状态表。迁移失败时不启动新版服务、不直接改 `dirty` 标记。基线 down 会删除业务数据，不是回滚应用的办法。

## Compose 与上线顺序

在新实例的工作目录从 `.env.example` 创建 `.env`，为 PostgreSQL 初始化账号、迁移和应用角色分别填入 `POSTGRES_PASSWORD`、`MIGRATION_DB_PASSWORD`、`APP_DB_PASSWORD`。另填 `AUTH_HASH_SECRET`、`MFA_ENCRYPTION_KEY`、`OPS_AUTH_TOKEN`、`ADMIN_PASSWORD` 和 `GRAFANA_ADMIN_PASSWORD`。不提交含密钥的文件。

```bash
docker compose --env-file .env --profile full up -d
```

`full` 仅运行现成镜像。设置 `KEEL_SERVER_IMAGE`、`KEEL_WEB_IMAGE` 或预先提供 `keel-single-server:local`、`keel-single-web:local`。后端镜像须默认运行 API、提供健康检查和 `/app/migrate`，并使用 `/var/lib/keel/uploads`；前端镜像须在 80 端口提供页面及反向代理。仅启动依赖可执行 `docker compose up -d postgres redis`。

沿用独立的 `keel-single` 项目及其 PostgreSQL、Redis、上传卷。`migration` 必须成功退出后才能启动 API；它不是常驻服务。Compose 示例用于本地运行；生产需要额外配置 HTTPS、Cookie、受信代理和 Redis 认证/网络隔离。自建生产环境先独立迁移、再切换前后端，并用 `/health/ready`、管理员登录及普通角色授权验证。

## 反向代理与 payload v1

在 Compose 中，Web 的 nginx 将 `/api/`、`/llms.txt`、`/mcp` 及健康检查路径转到 Go API。自管代理沿用精确匹配的根路由，勿让 SPA fallback 接管。保留 `/mcp` 的 `Authorization`、`Origin` 和 MCP 协议头；校验 `/llms.txt` 返回 Markdown，`POST /mcp` 返回 MCP 响应而不是 HTML。

- `/api/v1/auth/payload-key`：客户端和服务端用 ECDH P-256 握手。`key_id` 同时用作 HKDF-SHA256 salt，`info` 分别为 `keel/payload/v1 request` 与 `keel/payload/v1 response`，派生 AES-256-GCM 双向密钥。
- `/api/v1/*`：通常使用 `X-Payload: v1.<key_id>.<seq>[.<tag>]`；空体请求使用 4 段（含 proof tag），带体请求用 3 段，body 为密文（`application/octet-stream`），明文是 `Content-Type` 值、换行与原始 body。AAD 绑定 `key_id`、方法、URI、`Authorization`、`Idempotency-Key`；响应还绑定 HTTP 状态。代理不要改写参与校验的值。
- 握手本身、OIDC 登录/回调以及带票取件的 GET 不需要 payload 密文。下载票据签发接口仍走已认证、已授权的加密通道。
- 通道保存在处理握手的 API 进程内存中，TTL 5 分钟、最多 256 个 sequence。默认单进程；若自行使用多个 API 进程，同一通道的请求必须到同一进程。重启、路由漂移或通道过期可能返回 428，客户端应重新握手；不要用整个 `X-Payload` 做负载均衡键（`seq` 每次变化）。

## 运维端点、审计与备份

- `/metrics` 与 pprof 由独立监听器提供。配置 `OPS_AUTH_TOKEN`（至少 16 字符）后使用 Bearer 鉴权；未配 token 只允许回环访问。非回环绑定必须配 token，生产保持 pprof 关闭。
- 代理应正确传递来源地址，并在 `TRUSTED_PROXIES` 中仅列可信代理，否则登录限流和审计 IP 可能按代理地址计。`sys_logs` 的 `operation` 保留 30 天、`login` / `request` 保留 180 天；`cleanup_logs` 按批物理清理。
- 按需备份**新基线实例**：仅为备份进程设置 `BACKUP_DATABASE_DSN`，确保能读取业务数据和迁移状态；`bash deploy/verify-restore.sh <备份文件>` 使用隔离的维护连接创建临时库验证归档。真实恢复只能指向另一个已初始化角色和 schema、但没有业务对象的空库，不预跑迁移，也不覆盖现有实例。数据库备份只含文件元数据，实际上传对象需单独备份。

完整环境变量、生产校验与命令见官网[部署与运维](https://keel.sorks.cn/guide/deploy/)、[配置项参考](https://keel.sorks.cn/docs/configuration/)和[脚本与命令](https://keel.sorks.cn/docs/scripts/)。
