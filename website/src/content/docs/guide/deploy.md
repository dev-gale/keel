---
title: 部署与运维
description: 环境变量必填项、Compose 与源码部署、nginx 反代要点、payload 粘性路由、生产强制校验与备份恢复。
---

## 环境变量

配置来自 YAML 加环境变量覆盖，顺序是「YAML → 环境变量 → `Validate()`」。敏感字段在 `configs/` 中一律为空占位，由部署环境注入；缺失或非法时进程直接退出。

| 变量 | 要求 | 作用 |
| --- | --- | --- |
| `AUTH_HASH_SECRET` | ≥ 32 字符 | 令牌与口令哈希的密钥 |
| `MFA_ENCRYPTION_KEY` | ≥ 32 字符 | MFA 种子加密 |
| `ADMIN_PASSWORD` | ≥ 12 位且满足复杂度 | 首次初始化管理员 |
| `DATABASE_DSN` | 非空 | 迁移与种子用的连接串 |
| `RUNTIME_DATABASE_DSN` | 多租户生产必填 | 运行时角色，受 RLS 约束 |
| `REDIS_ADDR` | 非空 | 会话与缓存 |
| `OPS_AUTH_TOKEN` | ≥ 16 字符 | `/metrics`、pprof 的 Bearer 鉴权 |
| `METRICS_ADDR` | `host:port` | 指标监听，默认 `127.0.0.1:19090` |
| `PPROF_ADDR` | `host:port` | 设值即启用 pprof |

生成随机串：

```bash
openssl rand -hex 32    # AUTH_HASH_SECRET / MFA_ENCRYPTION_KEY
openssl rand -hex 24    # OPS_AUTH_TOKEN
```

`RUNTIME_DATABASE_DSN` 对应的角色必须 `NOSUPERUSER NOBYPASSRLS`。能绕过 RLS 的运行角色会让多租户隔离整体失效。

## Docker Compose

```bash
cp .env.example .env      # 填写上面的必填项
openssl rand -hex 24      # 生成 POSTGRES_PASSWORD / RUNTIME_DB_PASSWORD / GRAFANA_ADMIN_PASSWORD

docker compose --env-file .env up -d                     # postgres + redis
docker compose --env-file .env --profile full up -d      # + server + web + clamav
docker compose --env-file .env --profile observability up -d
```

| 服务 | 端口 | profile |
| --- | --- | --- |
| `postgres` | `5432:5432` | 默认 |
| `redis` | `6379:6379` | 默认 |
| `server` | 仅容器网络 `8080` | `full` |
| `web` | `8081:80` | `full` |
| `clamav` | — | `full` |
| `otel-collector` | `4317` / `4318` | `observability` |
| `tempo` | `3200` | `observability` |
| `prometheus` | `9091:9090` | `observability` |
| `grafana` | `3000:3000` | `observability` |

`server` 不映射宿主端口，外部只能经 `web` 容器里的 nginx 访问。因此 Compose 场景下前端与 API 同源，CORS 配置只对本地直连 8080 有用。

浏览器打开 <http://localhost:8081>，用 `ADMIN_USERNAME` / `ADMIN_PASSWORD` 登录。

## 源码部署

```bash
cd server && go build -trimpath -o /usr/local/bin/keel-api ./cmd/api
/usr/local/bin/keel-api -config /etc/keel/server.yaml
```

启动时会自动执行版本化迁移并跑引导种子（超管、组织、职位、字典、定时任务），然后才开始监听。

systemd 单元要点：`EnvironmentFile` 指向存放上述变量的文件，`ExecStart` 带 `-config`；`TimeoutStopSec` 要大于 `app.shutdown_timeout`（生产示例 15s），否则优雅关闭会被 SIGKILL 截断。

## nginx 反向代理要点

`deploy/nginx.conf` 目前只反代 `/api/` 与 `/health/live`，其余请求走 SPA fallback。**它缺少 `/llms.txt` 与 `/mcp` 的转发**——不补这两条，外部 Agent 请求 `llms.txt` 会拿到 `index.html`，`POST /mcp` 返回 405。

补齐后的关键片段：

```nginx
location /api/ {
    proxy_pass http://server:8080;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_read_timeout 120s;
    client_max_body_size 25m;
}

location = /llms.txt {
    proxy_pass http://server:8080/llms.txt;
}

location = /mcp {
    proxy_pass http://server:8080/mcp;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header Authorization $http_authorization;
    proxy_read_timeout 120s;
}

location = /health/ready {
    proxy_pass http://server:8080/health/ready;
}

location / {
    try_files $uri $uri/ /index.html;
}
```

两个容易踩的点：`X-Forwarded-For` 要生效必须把代理地址写进 `app.trusted_proxies`，否则 `ClientIP()` 拿到的是 nginx 的内网地址，审计里的 IP 全是代理 IP；`/mcp` 的 `Authorization` 头要显式透传，不要被上游的 rewrite 吃掉。

## 粘性路由：多实例的硬约束

payload v1 的会话密钥存在**发起握手的那个实例的内存**里：

```go
// server/internal/platform/payload/keys.go
type Transport struct {
	logger *slog.Logger
	mu     sync.Mutex
	keys   map[string]*channel
}
```

客户端在实例 A 握手拿到 `key_id`（16 字节盐，同时是 HKDF salt），后续 `X-Payload: v1.<key_id>.<seq>` 若落到实例 B，`lookup` 返回 `nil`，直接 `428 Precondition Required`。通道 TTL 5 分钟，单通道上限 256 个 sequence。

三条必须满足：

1. **LB 按 `key_id` 段或客户端会话做亲和**
2. **握手后 5 分钟内不可漂移**（TTL 就是 5 分钟，前端在 `ttl-15s` 处主动换新）
3. **扩容或滚动发布会让已建立的通道失效**——前端会收到 428 并自动重新握手，但错误率会短暂上升

按 `X-Payload` 整个头做哈希不行：同一通道每次 `seq` 都不同，会被打散到不同实例。要先用 `map` 抽出 key 段：

```nginx
map $http_x_payload $keel_payload_key {
    default             "";
    "~^v1\.(?<k>[^.]+)" $k;
}

upstream keel_backend {
    hash $keel_payload_key consistent;
    server 10.0.0.1:8080;
    server 10.0.0.2:8080;
}
```

按 Refresh Cookie（`$cookie_keel_refresh`）做哈希键也可行：同一浏览器的刷新令牌稳定，粘性因此稳定。若 LB 无法解析 `X-Payload`，可先用 `map` 把第二段映射成独立头（如 `X-Payload-Key-Id`）再对该头做哈希。

**做不到粘性路由就部署单实例。** 中后台系统的并发规模通常单实例够用，把复杂度花在别处更划算。

## 生产环境强制校验

`app.env: production` 时 `Validate()` 会拒绝以下配置：

| 检查 | 原因 |
| --- | --- |
| `hash_secret` 含示例值（`local-only` / `CHANGE`） | 示例值不能上线 |
| `cookie_secure=false` | Refresh Cookie 必须只在 HTTPS 传输 |
| `admin.password` 为空 | 首次初始化需要 |
| `scanning.enabled=false` 或 `engine != clamav` | 生产必须扫描上传文件 |
| `mfa.require_super=false` | `auth.mfa.require_super must be true in production` |
| OIDC 回调非 `https://` | 回调必须走 HTTPS |
| `cors_allowed_origins` 含 `*` | 禁止通配符 |
| pprof 启用但未放行 | `pprof must stay disabled in production; set observability.pprof_allow_in_prod=true to override` |

运维端点另有一层启动期校验（`validateOpsEndpoints`）：监听非回环地址却没配 `ops.auth_token` 会直接启动失败；`ops.auth_token` 短于 16 字符同样失败。Compose 的 `full` profile 把 `PPROF_ADDR` 设为空串，等于完全不监听。

## 运维端点鉴权

`/metrics` 与 `/debug/pprof/*` 由独立 ops server 承载，规则写在 `app/ops.go`：

- 配了 `OPS_AUTH_TOKEN` → 必须带 `Authorization: Bearer <token>`，SHA-256 后常量时间比较
- 没配 → **只放行回环来源**

```bash
curl -H "Authorization: Bearer $OPS_AUTH_TOKEN" http://127.0.0.1:19090/metrics
curl -H "Authorization: Bearer $OPS_AUTH_TOKEN" 'http://127.0.0.1:6060/debug/pprof/goroutine?debug=1'
```

跨容器抓取（Prometheus 抓 `server:9090`）意味着监听必须绑 `0.0.0.0`，因此**必须**同时配置 token，否则启动失败。这是刻意的约束：不允许出现"为了抓指标而裸奔"的部署。

## 备份与恢复

三个脚本覆盖「备份 → 验证 → 恢复」：

```bash
export DATABASE_DSN='postgres://<user>:<pass>@<host>:5432/keel?sslmode=require'
./scripts/backup-postgres.sh
# 产出 backups/postgres-<timestamp>.dump + .sha256 + .meta.json
```

```bash
export VERIFY_ADMIN_DSN='postgres://<user>:<pass>@<host>:5432/postgres?sslmode=require'
./scripts/verify-restore.sh backups/postgres-<timestamp>.dump
```

`verify-restore` 把 dump 恢复到临时库，校验 SHA-256、`schema_migrations` 是否 dirty、迁移版本与关键表行数，最后清理临时库。**没验证过的备份不算备份。**

```bash
export RESTORE_DATABASE_DSN='postgres://<user>:<pass>@<host>:5432/keel?sslmode=require'
./scripts/restore-postgres.sh backups/postgres-<timestamp>.dump
# 交互式确认，必须输入 RESTORE 才会执行
```

`restore` 用 `pg_restore --clean --if-exists`，会覆盖同名对象，只对确认过的目标库执行。数据库备份只含文件元数据，`sys_files` 指向的实际对象要按存储后端单独备份（本地卷时是 `/var/lib/keel/uploads`）。

升级顺序固定：备份 → 验证备份 → 停服务 → 换二进制 → 启动。迁移失败会留下 `dirty` 标记，后续启动被拒绝，此时唯一的退路就是这份已验证的备份。

有破坏性变更时后端与前端必须同窗口发布。例如 `000014` 把三个日志端点收敛为 `GET /api/v1/logs`：先发前端会让旧页面打已删除的接口，先发后端会让旧菜单 404。

## 相关页面

- 环境变量全量与校验规则：[配置项参考](/keel/docs/configuration/)
- 粘性路由的技术原因：[应用层加密](/keel/guide/payload/)
- 指标、追踪与延迟基线：[可观测性](/keel/guide/observability/)
- 迁移清单与回滚语义：[数据库迁移](/keel/docs/migrations/)
