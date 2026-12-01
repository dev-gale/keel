---
title: 部署与运维
description: 环境变量、Docker Compose、nginx 反向代理、payload 粘性路由要求与运维端点配置。
---

## 环境变量

配置文件中的敏感字段默认全部留空，必须由环境变量注入。配置加载顺序是
「YAML 默认值 → 环境变量覆盖 → `Validate()` 校验」，任何一步失败都会让进程退出。

### 必填项

| 变量 | 约束 | 失败信息 |
| --- | --- | --- |
| `AUTH_HASH_SECRET` | ≥ 32 字符 | `auth.hash_secret must contain at least 32 characters` |
| `DATABASE_DSN` | 非空 | `database.dsn is required` |
| `REDIS_ADDR` | 非空 | `redis.addr is required` |
| `ADMIN_PASSWORD` | ≥ 12 位 | `admin.password is required to initialize the admin account` |
| `MFA_ENCRYPTION_KEY` | ≥ 32 字符，`MFA_ENABLED=true` 时 | `auth.mfa.encryption_key must contain at least 32 characters` |
| `RUNTIME_DATABASE_DSN` | `APP_ENV=production` 且启用租户时 | `database.runtime_dsn is required for multi-tenant production` |

生成随机串：

```bash
openssl rand -hex 32    # AUTH_HASH_SECRET / MFA_ENCRYPTION_KEY
openssl rand -hex 24    # OPS_AUTH_TOKEN
```

### 常用可选项

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `HTTP_ADDR` | `:8080` | 业务端口 |
| `TRUSTED_PROXIES` | 空 | 逗号分隔的 CIDR，决定 `ClientIP()` 是否信任 `X-Forwarded-For` |
| `CORS_ALLOWED_ORIGINS` | 本地配置的两个 origin | 逗号分隔 |
| `AUTH_COOKIE_SECURE` | `false` | 生产强制 `true` |
| `AUTH_COOKIE_SAME_SITE` | `lax` | 跨站前端需 `none` + Secure |
| `METRICS_ENABLED` / `METRICS_ADDR` | `true` / `127.0.0.1:19090` | Prometheus 指标 |
| `PPROF_ADDR` | 空 | 设值即启用 pprof |
| `OPS_AUTH_TOKEN` | 空 | 运维端点 Bearer 鉴权 |
| `OTEL_ENABLED` / `OTEL_EXPORTER_OTLP_ENDPOINT` | `false` / 空 | 追踪导出 |
| `SCANNER_ENABLED` / `SCANNER_ENGINE` | `true` / `noop` | 文件扫描 |

### 生产环境额外强制

`app.env: production` 时 `Validate()` 会额外拒绝以下配置：

| 检查 | 原因 |
| --- | --- |
| `auth.hash_secret` 含 `local-only` 或 `CHANGE` | 示例值不能上线 |
| `auth.cookie_secure` 为 `false` | Refresh Cookie 必须只在 HTTPS 传输 |
| `admin.password` 为空 | 首次初始化需要 |
| `scanning.enabled=false` 或 `engine != clamav` | 生产必须扫描上传文件 |
| `mfa.encryption_key` 含 `CHANGE` 或 `local-`，或 `mfa.require_super=false` | 超管必须强制 MFA |
| OIDC 的 `frontend_url` / `redirect_url` 非 `https://` | 回调必须走 HTTPS |
| `cors_allowed_origins` 含 `*` | 禁止通配符 CORS |

## Docker Compose

仓库自带 `compose.yaml`，用 profile 分层：

```bash
cp .env.example .env    # 填写必填项
docker compose --env-file .env up -d                  # 仅 postgres + redis
docker compose --env-file .env --profile full up -d    # + server + web + clamav
docker compose --env-file .env --profile observability up -d
```

| 服务 | 端口映射 | profile |
| --- | --- | --- |
| `postgres` | `5432:5432` | 默认 |
| `redis` | `6379:6379` | 默认 |
| `server` | 不映射（仅容器网络 8080） | `full` |
| `web` | `8081:80` | `full` |
| `clamav` | — | `full` |
| `otel-collector` | `4317` / `4318` | `observability` |
| `tempo` | `3200` | `observability` |
| `prometheus` | `9091:9090` | `observability` |
| `grafana` | `3000:3000` | `observability` |

`full` profile 的关键配置：

```yaml
server:
  environment:
    DATABASE_DSN: postgres://admin:${POSTGRES_PASSWORD}@postgres:5432/keel?sslmode=disable
    RUNTIME_DATABASE_DSN: postgres://keel_runtime:${RUNTIME_DB_PASSWORD}@postgres:5432/keel?sslmode=disable
    CORS_ALLOWED_ORIGINS: http://localhost:8081,http://127.0.0.1:8081
    TRUSTED_PROXIES: 172.16.0.0/12
    PPROF_ADDR: ""
```

注意 `server` 不映射端口——外部只能通过 `web` 容器的 nginx 访问，
`/api/` 由 nginx 反代到 `server:8080`。同源部署因此不需要 CORS，
`CORS_ALLOWED_ORIGINS` 只对本地直连 8080 的场景有用。

`deploy/postgres-init.sh` 在 PostgreSQL 容器首次初始化时创建运行角色：

```sql
CREATE ROLE keel_runtime LOGIN PASSWORD '...' NOSUPERUSER NOBYPASSRLS;
GRANT USAGE ON SCHEMA public TO keel_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO keel_runtime;
```

`NOBYPASSRLS` 是必须的。如果运行角色能绕过 RLS，多租户隔离完全失效。

## 源码部署

```bash
cd server && go build -o /usr/local/bin/keel-api ./cmd/api
keel-api -config /etc/keel/server.yaml
```

systemd 单元示例：

```ini
[Unit]
Description=Keel API
After=network.target postgresql.service redis.service

[Service]
Type=simple
User=keel
EnvironmentFile=/etc/keel/keel.env
ExecStart=/usr/local/bin/keel-api -config /etc/keel/server.yaml
Restart=on-failure
RestartSec=5
TimeoutStopSec=20

[Install]
WantedBy=multi-user.target
```

`TimeoutStopSec` 要大于 `app.shutdown_timeout`（默认 10s，生产示例 15s），
否则 systemd 会在优雅关闭完成前 SIGKILL。启动顺序是：HTTP 停止接收新请求 →
metrics/pprof 关闭 → 业务服务关闭 → 任务调度器停止。

## nginx 反向代理

`deploy/nginx.conf` 是前端容器的配置，只反代 `/api/` 与 `/health/live`。
若要让 AI 三件套通过同源访问，需要补齐 `/llms.txt` 与 `/mcp`：

```nginx
upstream keel_backend {
    # payload 通道存在单实例内存，必须按 key 粘住同一实例
    hash $http_x_payload consistent;
    server keel-1.internal:8080;
    server keel-2.internal:8080;
}

server {
    listen 443 ssl;
    server_name <your-host>;

    # 前端 SPA
    location / {
        try_files $uri $uri/ /index.html;
    }

    location /api/ {
        proxy_pass http://keel_backend;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $remote_addr;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 120s;
        client_max_body_size 25m;
    }

    location = /llms.txt {
        proxy_pass http://keel_backend/llms.txt;
    }

    location = /mcp {
        proxy_pass http://keel_backend/mcp;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header Authorization $http_authorization;
        proxy_read_timeout 120s;
    }

    location /health/ {
        proxy_pass http://keel_backend;
    }
}
```

`X-Forwarded-For` 必须配 `app.trusted_proxies` 才能被 `c.ClientIP()` 采纳，
否则审计日志里的 IP 是 nginx 的内网地址。

## 粘性路由：多实例部署的硬约束

payload 加密的密钥存在**发起握手的那个实例的内存**里：

```go
type Transport struct {
	logger *slog.Logger
	mu     sync.Mutex
	keys   map[string]*channel
}
```

客户端在实例 A 上握手，拿到 `key_id`。后续请求若落到实例 B，`lookup` 返回 `nil`，
直接 `428 Precondition Required`。

必须满足三条：

1. **LB 按 `X-Payload` 头的 `key_id` 段或客户端会话做亲和**
2. **握手后 5 分钟内不可漂移**（`keyTTL` 就是 5 分钟）
3. **扩容/缩容会让已建立的通道失效**——滚动发布期间客户端会收到 428 并自动重新握手，
   前端已处理（`frontend/src/services/request.ts`），但会造成短暂的错误率上升

Nginx 的 `hash $http_x_payload consistent`：
`X-Payload` 的值是 `v1.<key_id>.<seq>`，同一通道的 `seq` 每次不同，
但 nginx 的 `hash` 是对整个字符串取哈希——这会导致同一 key 的不同请求落到不同实例。

因此正确做法是**按 cookie 或按用户做亲和**：

```nginx
upstream keel_backend {
    hash $cookie_keel_refresh consistent;
    server keel-1.internal:8080;
    server keel-2.internal:8080;
}
```

用 Refresh Cookie 做哈希键是可行的：`Path=/api/v1/auth` 限制的是浏览器发送范围，
nginx 仍能读到 Cookie 头。同一个浏览器的刷新令牌稳定，因此粘性稳定。

更稳妥的做法是在 nginx 里用 `map` 提取 `X-Payload` 的 key 段：

```nginx
map $http_x_payload $keel_payload_key {
    default            "";
    "~^v1\.(?<k>[^.]+)" $k;
}

upstream keel_backend {
    hash $keel_payload_key consistent;
    server keel-1.internal:8080;
    server keel-2.internal:8080;
}
```

**如果做不到粘性路由，就部署单实例。** 中后台系统的并发规模通常单实例足够，
把复杂度花在别处更划算。

## 运维端点

| 端点 | 监听 | 鉴权 |
| --- | --- | --- |
| `/health/live` | 业务端口 | 无 |
| `/health/ready` | 业务端口 | 无 |
| `/metrics` | `METRICS_ADDR` | 见下 |
| `/debug/pprof/*` | `PPROF_ADDR` | 见下 |

`/metrics` 与 pprof 由独立 ops server 承载，鉴权规则写在 `app/ops.go`：

```go
func opsAuthorized(r *http.Request, token string) bool {
	if token == "" {
		return isLoopbackRemote(r)
	}
	provided := bearerCredential(r.Header.Get("Authorization"))
	if provided == "" {
		return false
	}
	providedSum := sha256.Sum256([]byte(provided))
	tokenSum := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(providedSum[:], tokenSum[:]) == 1
}
```

- 配置了 `OPS_AUTH_TOKEN`（≥ 16 字符）→ 必须带 `Authorization: Bearer <token>`，
  用 SHA-256 后常量时间比较
- 未配置 → **只放行回环来源**

启动期校验（`validateOpsEndpoints`）把不安全配置挡在门外：

- 监听非回环地址但没配 `OPS_AUTH_TOKEN` → 启动失败
- `app.env=production` 且 `pprof_enabled=true` 但没设 `pprof_allow_in_prod=true` → 启动失败

抓取指标：

```bash
curl -H "Authorization: Bearer $OPS_AUTH_TOKEN" http://127.0.0.1:19090/metrics
```

Prometheus 抓取配置（`deploy/prometheus.yml`）：

```yaml
scrape_configs:
  - job_name: keel-server
    metrics_path: /metrics
    static_configs:
      - targets: ["server:9090"]
```

容器内 `server` 的 metrics 监听在 9090（`server.prod.example.yaml` 里
`metrics_addr: ":9090"`），与本地默认的 `127.0.0.1:19090` 不同。
跨容器抓取需要绑 `0.0.0.0`，因此**必须**同时配置 `ops.auth_token`。

## 迁移与升级

迁移在启动时自动执行（`database.Migrate` → `m.Up()`），也可以独立运行：

```bash
cd server && go run ./cmd/migrate -config configs/server.prod.example.yaml
```

升级流程：

```bash
# 1. 备份（必须先做）
./scripts/backup-postgres.sh

# 2. 验证备份可恢复
./scripts/verify-restore.sh backups/postgres-<timestamp>.dump

# 3. 停服务、换二进制、启动
systemctl stop keel-api
install -m 0755 keel-api-new /usr/local/bin/keel-api
systemctl start keel-api
```

`verify-restore.sh` 会把 dump 恢复到临时库并跑一致性检查。
没验证过的备份不算备份——迁移失败时 `schema_migrations` 会留下 dirty 标记，
必须人工介入，此时你唯一的退路就是这份备份。

**存在破坏性变更时，后端与前端必须同窗口发布。** 例如 `000014` 把
`GET /api/v1/operation-logs|login-logs|request-logs` 收敛为 `GET /api/v1/logs`：
先发前端会出现旧页面打已删除端点，先发后端会出现旧菜单 404。

## 回滚

| 迁移 | down 语义 |
| --- | --- |
| 000001–000011 | 完整可逆（删表/删列/删策略） |
| 000012 | **no-op**（`SELECT 1`）：回填行与后续显式保存无法区分 |
| 000013 | 对称可逆（改回 `GET /files/:id/download`） |
| 000014 | **尽力而为**：重建三张旧表并回填，ID 重生成、独有字段取默认值 |
| 000015 | 菜单/API 种子，down 删除新增行与关联 |

000014 之后回滚到 000013 会丢失日志表的原始 ID 与部分独有字段。
如果日志数据重要，回滚前先导出 `sys_logs`。

## 相关页面

- 环境变量与启动的完整对应：[快速开始](/keel/guide/getting-started/)
- 粘性路由的技术原因：[应用层加密](/keel/guide/payload/)
- 指标、追踪与延迟基线：[可观测性](/keel/guide/observability/)
