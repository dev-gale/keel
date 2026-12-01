---
title: 配置项参考
description: Keel 的 YAML 配置结构、完整环境变量表与启动期校验规则
---

Keel 的配置来自 YAML 文件加环境变量覆盖。敏感字段（口令、密钥）在 `configs/` 中一律为空占位，由部署环境通过环境变量注入。

## 加载顺序

`server/internal/config/config.go` 的 `Load` 按四步处理：

1. 读取 YAML 文件（默认 `configs/server.local.yaml`，可用 `-config` 参数覆盖）；
2. `applyEnv` 用环境变量覆盖同名项；
3. `applyDefaults` 补齐未设置的默认值；
4. `Validate` 校验，任一必填项缺失或取值非法时进程直接退出。

环境变量覆盖有一个前提：**只覆盖非空值**。`os.Getenv(key) != ""` 才写入，因此把变量设成空串不会清空 YAML 中已有的值。布尔项只认 `true`（大小写不敏感），其他字符串一律视为 `false`。

## 环境变量总表

### 基础与服务

| 环境变量 | 覆盖 YAML | 说明 |
| --- | --- | --- |
| `APP_ENV` | `app.env` | `local` / `production`；`production` 会启用 release 模式与额外校验 |
| `HTTP_ADDR` | `app.http_addr` | 监听地址，默认 `:8080` |
| `TRUSTED_PROXIES` | `app.trusted_proxies` | 逗号分隔的代理地址，写入 Gin 的 `SetTrustedProxies` |
| `CORS_ALLOWED_ORIGINS` | `app.cors_allowed_origins` | 逗号分隔的允许来源，必须带协议与端口 |

### 数据库

| 环境变量 | 覆盖 YAML | 说明 |
| --- | --- | --- |
| `DATABASE_DSN` | `database.dsn` | **必填**，迁移与迁移账号连接串 |
| `RUNTIME_DATABASE_DSN` | `database.runtime_dsn` | 运行时（受 RLS 约束）连接串；多租户生产必填 |
| `DATABASE_LOG_LEVEL` | `database.log_level` | 仅 `warn` 或 `info` |

连接池参数 `max_open_conns`、`max_idle_conns`、`conn_max_lifetime`、`conn_max_idle_time`、`tenant_*` 只能写在 YAML 中。

### Redis

| 环境变量 | 覆盖 YAML | 说明 |
| --- | --- | --- |
| `REDIS_ADDR` | `redis.addr` | **必填**，`host:port` |
| `REDIS_PASSWORD` | `redis.password` | 无口令时留空 |

`redis.db` 仅支持 YAML。

### 认证与会话

| 环境变量 | 覆盖 YAML | 说明 |
| --- | --- | --- |
| `AUTH_HASH_SECRET` | `auth.hash_secret` | **必填**，≥32 字符；令牌与验证码 HMAC 的根密钥 |
| `AUTH_COOKIE_SECURE` | `auth.cookie_secure` | 生产必须为 `true` |
| `AUTH_COOKIE_SAME_SITE` | `auth.cookie_same_site` | `lax` / `strict` / `none` |
| `ADMIN_USERNAME` | `admin.username` | 初始化管理员用户名 |
| `ADMIN_PASSWORD` | `admin.password` | **首次初始化必填**，≥12 位且满足复杂度 |

会话 TTL 与失败锁定参数只在 YAML：`access_ttl`（默认 15m）、`refresh_ttl`（7d）、`session_absolute_ttl`（30d）、`max_sessions_per_user`（10）、`cookie_name`（`keel_refresh`）、`login_max_failures`（5）、`login_window`（1m）、`password_min_length`（12）、`captcha_enabled`（false）。

### MFA

| 环境变量 | 覆盖 YAML | 说明 |
| --- | --- | --- |
| `MFA_ENABLED` | `auth.mfa.enabled` | 关闭时不校验加密密钥 |
| `MFA_REQUIRE_SUPER` | `auth.mfa.require_super` | 超级管理员强制绑定；生产必须为 `true` |
| `MFA_ISSUER` | `auth.mfa.issuer` | TOTP 发行方名称，默认取 `app.name` |
| `MFA_ENCRYPTION_KEY` | `auth.mfa.encryption_key` | **MFA 开启时必填**，≥32 字符 |

`challenge_ttl`（5m）与 `recovery_codes`（10，取值 5–20）只在 YAML。

### OIDC

| 环境变量 | 覆盖 YAML | 说明 |
| --- | --- | --- |
| `OIDC_ENABLED` | `auth.oidc.enabled` | 开启后必须配置至少一个 provider |
| `OIDC_FRONTEND_URL` | `auth.oidc.frontend_url` | 回调后跳转的前端地址，生产必须 `https://` |

provider 的 `name`、`issuer`、`client_id`、`client_secret`、`redirect_url` 只能写在 YAML 的 `auth.oidc.providers` 列表里，`scopes` 缺省为 `openid profile email`。

### 存储与文件扫描

存储配置（`storage.*`）没有环境变量映射，只能写 YAML：`default_provider`（`local`）、`local_root`（`./data/uploads`）、`max_upload_mb`（20），以及 `qiniu.*`、`cos.*` 的凭据块。

| 环境变量 | 覆盖 YAML | 说明 |
| --- | --- | --- |
| `SCANNER_ENABLED` | `scanning.enabled` | 生产必须为 `true` |
| `SCANNER_ENGINE` | `scanning.engine` | `clamav` 或 `noop` |
| `SCANNER_ADDRESS` | `scanning.address` | clamav 必填，形如 `clamav:3310` |
| `SCANNER_INLINE` | `scanning.inline_scan` | 上传时同步扫描 |
| `SCANNER_TIMEOUT` | `scanning.timeout` | Go duration，默认 `30s` |
| `SCANNER_BATCH_SIZE` | `scanning.batch_size` | 1–100，默认 20 |
| `SCANNER_MAX_ATTEMPTS` | `scanning.max_attempts` | 1–10，默认 3 |

### 可观测与运维端点

| 环境变量 | 覆盖 YAML | 说明 |
| --- | --- | --- |
| `METRICS_ENABLED` | `observability.metrics_enabled` | 指标服务开关 |
| `METRICS_ADDR` | `observability.metrics_addr` | 默认 `127.0.0.1:19090` |
| `PPROF_ENABLED` | `observability.pprof_enabled` | 生产默认关闭 |
| `PPROF_ADDR` | `observability.pprof_addr` | 默认 `127.0.0.1:6060` |
| `OPS_AUTH_TOKEN` | `observability.ops.auth_token` | ≥16 字符；非回环监听必须配置 |
| `OTEL_ENABLED` | `observability.otel_enabled` | 开启时 `otel_endpoint` 必填 |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | `observability.otel_endpoint` | OTLP 接收端 |
| `OTEL_INSECURE` | `observability.otel_insecure` | 明文 gRPC |
| `OTEL_SAMPLE_RATE` | `observability.otel_sample_rate` | 0–1，默认 1.0 |
| `OTEL_TIMEOUT` | `observability.otel_timeout` | 默认 `10s` |

### 进程级与测试

| 环境变量 | 用途 |
| --- | --- |
| `KEEL_SKILLS_DIR` | 覆盖 Agent Skills 目录（默认优先 `../skills`，回落到 `skills`） |
| `SERVER_CONFIG` | `scripts/dev.sh`、`scripts/migrate.sh` 使用的配置路径 |
| `TEST_DATABASE_DSN` / `TEST_RUNTIME_DATABASE_DSN` / `TEST_REDIS_ADDR` | Go 集成测试；缺省时相关用例自动跳过 |
| `RESTORE_DATABASE_DSN` | `scripts/restore-postgres.sh` 的目标库 |
| `VERIFY_ADMIN_DSN` | `scripts/verify-restore.sh` 的维护连接（需可建库） |
| `LOCAL_STORAGE_ROOT` | `scripts/check-file-consistency.sh` 的本地存储根目录 |
| `PG_DUMP` / `PG_RESTORE` / `PSQL` | 覆盖备份脚本使用的 PostgreSQL 客户端二进制 |

## 配置文件结构

`configs/server.local.yaml` 的骨架，敏感项留空由环境变量注入：

```yaml
app:
  name: keel-admin
  env: local
  http_addr: ":8080"
  trusted_proxies: []
  cors_allowed_origins: ["http://localhost:8000", "http://127.0.0.1:8000"]
  shutdown_timeout: 10s

database:
  dsn: "postgres://keel@127.0.0.1:5439/keel?sslmode=disable"
  runtime_dsn: "postgres://keel_runtime@127.0.0.1:5439/keel?sslmode=disable"
  max_open_conns: 20
  max_idle_conns: 10
  conn_max_lifetime: 1h

redis:
  addr: "127.0.0.1:6379"
  password: ""
  db: 0

auth:
  hash_secret: ""          # AUTH_HASH_SECRET
  access_ttl: 15m
  refresh_ttl: 168h
  session_absolute_ttl: 720h
  max_sessions_per_user: 10
  cookie_name: "keel_refresh"
  cookie_secure: false
  cookie_same_site: "lax"
  login_max_failures: 5
  login_window: 1m
  password_min_length: 12
  captcha_enabled: false
  mfa:
    enabled: true
    require_super: false
    issuer: "Keel"
    encryption_key: ""     # MFA_ENCRYPTION_KEY
    challenge_ttl: 5m
    recovery_codes: 10
  oidc:
    enabled: false
    frontend_url: "http://localhost:8000"
    providers: []

admin:
  username: "admin"
  password: ""             # ADMIN_PASSWORD

features:
  tenant_enabled: true

storage:
  default_provider: "local"
  local_root: "./data/uploads"
  max_upload_mb: 20

scanning:
  enabled: true
  engine: "noop"
  timeout: 30s
  max_scan_mb: 20
  batch_size: 20
  max_attempts: 3
  inline_scan: true

observability:
  metrics_enabled: true
  metrics_addr: "127.0.0.1:19090"
  pprof_enabled: false
  pprof_addr: "127.0.0.1:6060"
  ops:
    auth_token: ""
  otel_enabled: false
  otel_endpoint: ""
```

生产模板 `configs/server.prod.example.yaml` 把口令与密钥写成 `CHANGE_ME` 占位。启动校验会拒绝仍含 `CHANGE` 或 `local-only` 的 `auth.hash_secret` 与 `auth.mfa.encryption_key`。

## 必填项校验规则

以下规则来自 `Config.Validate()`，命中即启动失败并输出单行错误：

| 规则 | 失败信息 |
| --- | --- |
| `database.dsn` 为空 | `database.dsn is required` |
| `redis.addr` 为空 | `redis.addr is required` |
| 多租户 + `env=production` 但无 `runtime_dsn` | `database.runtime_dsn is required for multi-tenant production` |
| `auth.hash_secret` 短于 32 字符 | `auth.hash_secret must contain at least 32 characters` |
| MFA 开启但密钥短于 32 字符 | `auth.mfa.encryption_key must contain at least 32 characters` |
| `recovery_codes` 不在 5–20 | `auth.mfa.recovery_codes must be between 5 and 20` |
| OIDC 开启但缺 frontend_url 或 providers | `auth.oidc.frontend_url is required` / `... providers must not be empty` |
| OIDC provider 缺字段或重名 | `missing required fields` / `duplicate auth.oidc provider` |
| `otel_sample_rate` 超出 0–1 | `observability.otel_sample_rate must be between 0 and 1` |
| 开启 tracing 但无 endpoint | `observability.otel_endpoint is required when tracing is enabled` |
| `scanning.engine` 非 `clamav`/`noop` | `scanning.engine must be clamav or noop` |
| `max_scan_mb` 小于 `max_upload_mb` | `scanning.max_scan_mb must be greater than or equal to storage.max_upload_mb` |
| 连接池参数为负 | `database pool settings must be non-negative` |

## 运维端点校验

`validateOpsEndpoints` 对 metrics 与 pprof 单独把关：

- `OPS_AUTH_TOKEN` 非空时长度必须 ≥16，否则报 `observability.ops.auth_token must contain at least 16 characters`；
- 监听地址必须是 `host:port`；非回环（非 `127.0.0.1`、非 `::1`、非 `localhost`）绑定必须同时配置 token，否则报 `binds a non-loopback interface; set observability.ops.auth_token ...`；
- `env=production` 时 `pprof_enabled=true` 直接失败，除非显式设置 `observability.pprof_allow_in_prod=true`。

## 生产环境额外校验

`APP_ENV=production` 时还会强制：

- `auth.cookie_secure=true`；
- `admin.password` 非空（仅首次初始化需要，但校验不区分）；
- `scanning.enabled=true` 且 `scanning.engine=clamav`；
- MFA 开启时 `require_super=true`，且密钥不含示例值；
- OIDC 的 `frontend_url` 与各 provider 的 `redirect_url` 必须 `https://`；
- CORS 来源不得为 `*`。

生成密钥的常用命令：

```bash
openssl rand -hex 32   # AUTH_HASH_SECRET / MFA_ENCRYPTION_KEY
openssl rand -hex 24   # OPS_AUTH_TOKEN
```

相关页面：[数据库迁移](/keel/docs/migrations/)、[脚本与命令](/keel/docs/scripts/)、[常见问题](/keel/docs/faq/)。
