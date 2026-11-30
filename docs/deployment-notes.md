# 部署注意事项（deployment-notes）

> 适用范围：`server/`（HEAD 69029cb，含 000014）+ `frontend/`。对齐 `.github/workflows/ci.yml` 与 `configs/server.local.yaml` / `server.prod.example.yaml`。

## 1. 应用层加密粘性路由（payload-key 握手与会话亲和）

所有 `/api/v1/*` 业务请求走 payload 传输层（`internal/platform/payload`），握手端点 `/api/v1/auth/payload-key` 之外一律密文：

- 握手：客户端生成 ECDH P256 临时密钥对，POST `{"version":"v1","public_key":<b64url>}`；服务端返回 `key_id`（16 字节盐，同时是 HKDF salt）、服务端公钥、`ttl_seconds=300`、`max_requests=256`。
- 派生：ECDH 共享密钥 + `key_id` 盐做 HKDF-SHA256，info 分别为 `keel/payload/v1 request|response`，AES-256-GCM 双向密钥。
- 请求：`X-Payload: v1.<key_id>.<seq>[.<tag>]`；GET 为 4 段（空体 proof tag），POST 为 3 段且 body 为 `Content-Type+\n+原文` 的 GCM 密文（`application/octet-stream`）。AAD 绑定 `key_id/method/URI/Authorization/Idempotency-Key`，响应 AAD 再绑 `status`。
- 会话亲和（**LB 必读**）：`key_id → 通道` 存在**发起握手的那个实例的内存**（`Transport.keys` map），其他实例无法解密。多实例部署必须在 LB 层按 `key_id`（或客户端会话）粘住同一实例；握手后 5 分钟内不可漂移。
- 限制与轮换：单 key 上限 256 个 sequence（防重放，`claim` 位图），TTL 5 分钟；前端在 `ttl-15s` 处主动换新 key（`frontend/src/services/request.ts`），收到 `428 Precondition Required` 时丢弃当前通道重新握手。服务端同时最多保留 4096 个通道。
- 免密文范围：仅 `/auth/payload-key`（握手前）与 GET 的 `/auth/oidc/:provider/login|callback`、`/files/:id/download` 豁免。

## 2. 运维端点 token（metrics / pprof）

`/metrics`（默认 `127.0.0.1:19090`）与 pprof（默认 `127.0.0.1:6060`）由独立 ops server 提供（`internal/app/ops.go`）：

- 鉴权：配置了 `observability.ops.auth_token` 时必须带 `Authorization: Bearer <token>`（SHA-256 后常量时间比较，≥16 字符）；未配置 token 时**仅回环来源**放行。
- 校验规则（`config.validateOpsEndpoints`，BE-P1-09）：**非回环地址监听必须配 `ops.auth_token`**，否则启动失败；`env=production` 时 `pprof_enabled=true` 直接报错，除非显式 `pprof_allow_in_prod=true`——生产应保持 `pprof_enabled: false`。
- token 生成：`openssl rand -hex 24`。抓取指标示例：`curl -H "Authorization: Bearer $TOKEN" http://127.0.0.1:19090/metrics`。

## 3. 迁移清单（000010 ~ 000014）

golang-migrate，表 `schema_migrations`（单行 version+dirty）。每条均在事务内执行。

| 版本 | 行为 | down 语义 |
|---|---|---|
| 000010_security_outbox | `sys_users`/`sys_tenants` 加 `security_version`；建 `outbox_events`（RLS+tenant_isolation 策略、pending 部分索引） | 完整可逆：删策略/R LS/表，回滚两列 |
| 000011_session_security_versions | `auth_sessions` 加 `user_sv`/`tenant_sv`/`access_pending_at` + pending 部分索引 | 完整可逆：删索引与三列 |
| 000012_explicit_role_menu_grants | 递归展开：为仅授父节点的旧式授权补全子菜单显式行，并为所有授权补齐祖先链 | **no-op（`SELECT 1`）**：回填行与后续显式保存无法区分，降级时保留 |
| 000013_file_download_ticket_permission | `GET /api/v1/files/:id/download` API 原位改 `POST /api/v1/files/:id/download-ticket`（menu 授权经 api_id 保留，含克隆租户） | 对称可逆：改回 GET download |
| 000014_unified_sys_logs | 三合一（详见下） | 尽力而为（见下） |

### 000014 细节（sys_logs 三表合一）

- 新表 `sys_logs`：`type ∈ (operation,login,request)` 判别列 + 统一审计列（`result/status_code/latency_ms/success/reason_code` 等）；login 行 CHECK 要求 `success/reason_code` 非空。RLS+FORCE，策略含 `tenant_id=0` 匿名哨兵行可见规则（**迁移前已存在的匿名历史行按 tenant=1 声明口径保留**，`SET LOCAL row_security=off` 保证迁移连接可读全量历史）。
- 数据搬移：三旧表合并插入（共享字段映射，request 的 `result` 按 2xx=succeeded、401/403=denied、其余=failed 派生）；完成后 **DROP 三旧表**。
- 菜单/API 原位 morph：`GET /api/v1/operation-logs`→`GET /api/v1/logs`（API 行原位 UPDATE，授权保留）；`system_operation_log` 菜单原位改 `system_log`/`/system/logs`；`system_operation_log`+`system_log` 的角色授权复制到新菜单；三旧 API/两旧菜单删除，旧菜单的按钮子节点挂到新菜单。
- **down 是尽力而为**：重建三旧表并回填（ID 重生成、独有字段取默认值、IP 列丢失）；合并后的授权因来源已丢失会复制到全部三个旧菜单；`system_log` 菜单只 morph 回 `system_operation_log`（login/request 子菜单重建）。回滚后不保证与 000013 前逐行一致。

## 4. 环境变量总表

对齐 `internal/config/config.go applyEnv` 与 CI（`.github/workflows/ci.yml`）；同名 YAML 键见 `configs/server.local.yaml`。

| 环境变量 | 覆盖 YAML | CI 用值 |
|---|---|---|
| `APP_ENV` | `app.env` | — |
| `HTTP_ADDR` | `app.http_addr` | — |
| `TRUSTED_PROXIES`（逗号分隔） | `app.trusted_proxies` | — |
| `CORS_ALLOWED_ORIGINS`（逗号分隔） | `app.cors_allowed_origins` | — |
| `DATABASE_DSN` | `database.dsn` | `postgres://postgres:postgres@127.0.0.1:5432/keel_{test,e2e}?sslmode=disable` |
| `RUNTIME_DATABASE_DSN` | `database.runtime_dsn` | `postgres://keel_runtime:<PASSWORD>@…`（多租户生产必填） |
| `REDIS_ADDR` / `REDIS_PASSWORD` | `redis.addr`/`redis.password` | `127.0.0.1:6379` |
| `AUTH_HASH_SECRET`（≥32 字符） | `auth.hash_secret` | — |
| `AUTH_COOKIE_SECURE` / `AUTH_COOKIE_SAME_SITE` | `auth.cookie_*` | — |
| `ADMIN_USERNAME` / `ADMIN_PASSWORD` | `admin.username`/`admin.password` | — |
| `MFA_ENABLED` / `MFA_REQUIRE_SUPER` / `MFA_ISSUER` / `MFA_ENCRYPTION_KEY`（≥32 字符） | `auth.mfa.*` | — |
| `OIDC_ENABLED` / `OIDC_FRONTEND_URL` | `auth.oidc.*` | — |
| `METRICS_ENABLED` / `METRICS_ADDR` | `observability.metrics_*` | — |
| `PPROF_ENABLED` / `PPROF_ADDR` | `observability.pprof_*` | — |
| `OPS_AUTH_TOKEN`（≥16 字符） | `observability.ops.auth_token` | — |
| `OTEL_ENABLED` / `OTEL_EXPORTER_OTLP_ENDPOINT` / `OTEL_INSECURE` / `OTEL_SAMPLE_RATE` / `OTEL_TIMEOUT` | `observability.otel_*` | — |
| `SCANNER_ENABLED` / `SCANNER_ENGINE` / `SCANNER_ADDRESS` / `SCANNER_INLINE` / `SCANNER_TIMEOUT` / `SCANNER_BATCH_SIZE` / `SCANNER_MAX_ATTEMPTS` | `scanning.*` | — |

测试侧另有 `TEST_DATABASE_DSN` / `TEST_RUNTIME_DATABASE_DSN` / `TEST_REDIS_ADDR`（go test 用），e2e 侧 `PG_DUMP` / `PG_RESTORE` / `VERIFY_ADMIN_DSN`。

## 5. BE + FE 原子发布要求

- 000014 改变了接口与路由契约：`GET /api/v1/operation-logs|login-logs|request-logs` 移除（404），统一为 `GET /api/v1/logs?type=…`；菜单从三个日志页收敛为 `/system/logs`。**后端与前端必须同窗口发布**：先 FE 后 BE 会出现旧页面打已删除端点；先 BE 后 FE 会出现旧菜单 404/新端点 428（payload 层不变，无需前端密钥迁移）。
- OpenAPI 已同步（删三 path、增 `/logs` + LogView）；`/jobs` 列表新增 `next_run_at` 字段（F-28），旧前端对该字段向后兼容（多字段无害），可先行。
- 若 FE 无法原子发布，临时窗口内保持旧菜单不可见（软删/隐藏）再切流量。

## 6. 日志 retention

`audit.Service.Cleanup`（批量 500 行/批，最多 20 轮/类型）：

| type | 保留天数 |
|---|---|
| operation | 30 |
| login | 180 |
| request | 180 |

过期数据物理删除（`DeleteBefore`）；`sys_logs` 的 RLS 确保 tenant 隔离下清理不受影响。
