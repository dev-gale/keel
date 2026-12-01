---
title: API 参考
description: 接口分组、鉴权要求、payload 加密约定与错误码语义
---

Keel 的 HTTP 接口分三类：公开路由、`/api/v1/auth/*` 认证接口、`/api/v1/*` 受保护业务接口。除公开路由外，所有 `/api/v1` 请求都走 payload v1 加密传输层。

## 通用约定

- 基础前缀 `/api/v1`；请求与响应均为 JSON。
- 响应统一信封：`{"code":0,"message":"ok","data":{...},"request_id":"..."}`。成功时 `code=0`。
- 分页返回 `data.items`、`data.total`、`data.page`、`data.page_size`。`page` 从 1 开始，`page_size` 默认 20、上限 100；超限被截断为 100 而不是报错。
- 每个响应都带 `X-Request-ID`，请求头带 `X-Request-ID` 时沿用客户端值（≤100 字符）。
- 列表接口不返回 204：删除类操作也返回 200 + 空 `data`。
- `Cache-Control: no-store` 由 `/api/v1` 组统一设置。

## 公开路由

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| `GET` | `/health/live` | 进程可响应即 200 |
| `GET` | `/health/ready` | PostgreSQL 与 Redis 就绪检查，失败返回 503 |
| `GET` | `/llms.txt` | LLM 可发现的项目索引，`text/plain; charset=utf-8` |
| `POST` | `/mcp` | 内置 MCP Server，JSON-RPC 2.0，需 Bearer |
| `GET` | `/metrics` | 独立 ops server（默认 `127.0.0.1:19090`），不在 API 端口 |

`/health/ready` 的响应体随依赖状态变化：PostgreSQL 失败时只含 `{"status":"unavailable","postgres":false}`（省略 `redis` 字段）；Redis 失败时为 `{"status":"unavailable","postgres":true,"redis":false}`。

## payload 加密要求

除以下白名单外，`/api/v1/*` 的所有请求都必须携带有效的 `X-Payload`：

- `POST /api/v1/auth/payload-key`（握手本身）；
- `GET /api/v1/auth/oidc/:provider/login`、`GET /api/v1/auth/oidc/:provider/callback`（浏览器跳转）；
- `GET /api/v1/files/:id/download`（浏览器直接下载）。

握手请求体：

```json
{"version": "v1", "public_key": "<Base64URL 编码的 P-256 临时公钥>"}
```

响应：

```json
{"version":"v1","key_id":"<22 字符 Base64URL>","public_key":"<服务端公钥>","ttl_seconds":300,"max_requests":256}
```

握手后请求头为 `X-Payload: v1.<key_id>.<seq>`，或带体请求的 `v1.<key_id>.<seq>.<tag>`：

- GET/HEAD：4 段，第 4 段是 16 字节空体 proof tag 的 Base64URL。
- 其余方法：3 段，`Content-Type: application/octet-stream`，body 是 `Content-Type 明文 + \n + 原始 body` 的 AES-256-GCM 密文。

密钥派生：ECDH 共享密钥 + `key_id`（16 字节盐）做 HKDF-SHA256，info 分别为 `keel/payload/v1 request` 与 `keel/payload/v1 response`。AAD 绑定 `key_id / method / URI / Authorization / Idempotency-Key`，响应 AAD 额外绑定状态码。

限制：单 key 256 个 sequence（防重放位图）、TTL 300 秒、服务端最多 4096 个通道。密钥存在**发起握手那个实例的内存**里，多实例部署必须在负载均衡层按 `key_id` 做会话粘滞。

握手端点自身不过加密层，但受 body 大小限制（1024 字节）。`/api/v1/files` 上传走同一层，允许体积为 `max_upload_mb + 1` MB。

## 认证接口

`/api/v1/auth/*` 下分两段：未登录可访问的部分与 `RequireAuth` 保护的部分。

| 方法 | 路径 | 鉴权 | 说明 |
| --- | --- | --- | --- |
| `POST` | `/auth/payload-key` | 无 | payload v1 握手 |
| `POST` | `/auth/login` | 无 | 提交 `tenant_code`、`username`、`password`，可带验证码与 `device_name` |
| `POST` | `/auth/refresh` | Refresh Cookie | 轮换刷新令牌，校验 Origin |
| `GET` | `/auth/captcha` | 无 | 算术验证码；`captcha_enabled=false` 时返回 `{"enabled":false}` |
| `GET` | `/auth/mfa/challenge` | MFA 挑战 Cookie | 读取挑战上下文 |
| `POST` | `/auth/mfa/verify` | MFA 挑战 Cookie | 提交 TOTP 或恢复码 |
| `POST` | `/auth/mfa/recovery` | MFA 挑战 Cookie | 恢复码登录 |
| `POST` | `/auth/mfa/setup`、`/auth/mfa/confirm` | MFA 挑战 Cookie | 首登强制绑定流程 |
| `POST` | `/auth/mfa/enroll/setup`、`/auth/mfa/enroll/confirm` | MFA 挑战 Cookie | 首登绑定别名路由；需在 `sys_apis` 注册 |
| `GET` | `/auth/oidc/providers` | 无 | 已启用 provider 清单 |
| `GET` | `/auth/oidc/:provider/login`、`/callback` | 无 | 浏览器跳转，跳过 payload |
| `GET` | `/auth/me`、`/auth/sessions`、`/auth/security` | Bearer | 当前身份、会话列表、MFA 安全状态 |
| `POST` | `/auth/logout`、`/auth/switch-tenant` | Bearer | 登出、切换租户 |
| `DELETE` | `/auth/sessions/:id` | Bearer | 撤销指定会话 |
| `PUT` | `/auth/password` | Bearer | 修改密码 |
| `POST` | `/auth/account/mfa/setup`、`/confirm`、`DELETE /auth/account/mfa` | Bearer | 自助绑定/解绑 MFA |
| `POST` | `/auth/oidc/:provider/link`、`DELETE .../link` | Bearer | 绑定或解绑外部身份 |

Access Token 只放内存并由 `Authorization: Bearer` 携带；Refresh Token 存 HttpOnly Cookie（默认名 `keel_refresh`），登录响应不返回。`/auth/refresh` 会校验 `Origin` 是否命中 `CORS_ALLOWED_ORIGINS`（允许完整 origin、裸 host 或 scheme+host 三种写法）。

## 业务接口分组

受保护接口经 `RequireAuth` + Casbin 中间件，按「方法 + 路由模板」校验授权。分组名来自 `sys_apis.group_name`，由迁移 `000015_seed_navigation` 写入 73 条 API 行。

### 账户安全（4 条）

`POST /api/v1/auth/mfa/enroll/setup`、`POST /api/v1/auth/mfa/enroll/confirm`、`POST /api/v1/auth/account/mfa/confirm`、`DELETE /api/v1/auth/oidc/:provider/link`。这 4 条虽在 `/auth/` 前缀下，仍被纳入 Casbin 授权与 `sys_apis` 注册表。

### 用户管理（10 条）

```text
GET    /api/v1/users
GET    /api/v1/users/:id
POST   /api/v1/users
PUT    /api/v1/users/:id
DELETE /api/v1/users/:id
PUT    /api/v1/users/:id/roles
PUT    /api/v1/users/:id/status
POST   /api/v1/users/:id/reset-password
POST   /api/v1/users/:id/revoke-sessions
POST   /api/v1/users/:id/mfa/reset
```

### 角色管理（8 条）

`GET|POST /api/v1/roles`、`GET /api/v1/roles/options`、`GET|PUT|DELETE /api/v1/roles/:id`、`PUT /api/v1/roles/:id/status`、`PUT /api/v1/roles/:id/menus`。

### 菜单管理与 API 管理（各 5 条）

`GET|POST /api/v1/menus`、`GET|PUT|DELETE /api/v1/menus/:id`；`GET|POST /api/v1/apis`、`GET /api/v1/apis/options`、`PUT|DELETE /api/v1/apis/:id`。

### 组织架构与职位管理（各 4–5 条）

`GET|POST /api/v1/orgs`、`PUT|DELETE /api/v1/orgs/:id`；`GET|POST /api/v1/positions`、`GET /api/v1/positions/options`、`PUT|DELETE /api/v1/positions/:id`。

### 租户套餐与租户（各 3 条）

`GET|POST /api/v1/tenant-packages`、`PUT /api/v1/tenant-packages/:id`；`GET|POST /api/v1/tenants`、`PUT /api/v1/tenants/:id`。

### 日志记录（1 条）

`GET /api/v1/logs`。查询参数：

| 参数 | 说明 |
| --- | --- |
| `type` | `operation` / `login` / `request`，其他值返回 400 |
| `username`、`module`、`action`、`result` | 精确匹配过滤 |
| `request_id`、`method`、`route_path` | 请求日志维度 |
| `success`、`mine` | 布尔字符串 |
| `start_at`、`end_at` | RFC3339；只允许 `Z` 或 `±HH:MM` 偏移；跨度上限 90 天 |

### 字典管理（9 条）

`GET|POST /api/v1/dict-types`、`PUT|DELETE /api/v1/dict-types/:id`、`GET|POST /api/v1/dict-items`、`PUT|DELETE /api/v1/dict-items/:id`、`GET /api/v1/dicts/:code`。

### 文件管理（6 条 + 1 条下载豁免）

`GET|POST /api/v1/files`、`POST /api/v1/files/:id/download-ticket`、`POST /api/v1/files/rescan-all`、`POST /api/v1/files/:id/rescan`、`DELETE /api/v1/files/:id`。`GET /api/v1/files/:id/download` 挂在未鉴权的 `api` 组上、且不登记 `sys_apis`——它的授权来自签发下载票据的接口，`verifyRouteRegistry` 对此有一条显式豁免。

### 定时任务（8 条）

`GET|POST /api/v1/jobs`、`PUT|DELETE /api/v1/jobs/:id`、`PUT /api/v1/jobs/:id/status`、`POST /api/v1/jobs/:id/trigger`、`GET /api/v1/jobs/:id/runs`、`GET /api/v1/job-runs/:id`。

### AI 集成（2 条）

`GET /api/v1/skills`、`GET /api/v1/skills/:name`。细节见 [Agent Skills](/keel/docs/skills/)。

## 路由注册表一致性

启动时会比对 Gin 注册的路由与 `sys_apis` 中启用的记录（`verifyRouteRegistry`）：

- 受保护路由未登记 → **启动失败**，报 `protected route <METHOD> <path> is not registered in sys_apis`；
- 登记了但无对应路由 → 只打 warning，不阻断启动。

因此新增业务接口必须同步新增 `sys_apis` 行（推荐写进版本化迁移），否则服务起不来。

## 错误码约定

错误响应同样是信封格式，`data` 省略：

```json
{"code":40300,"message":"permission denied","request_id":"..."}
```

| `code` | HTTP | 含义 |
| --- | --- | --- |
| `0` | 200/201 | 成功 |
| `40000` | 400 | 参数非法（含分页、时间格式、枚举值） |
| `40100` | 401 | 未认证 |
| `40101` | 401 | 登录失败（用户名或密码错、账号停用，两者不区分） |
| `40102` | 401 | Access Token 无效 |
| `40103` | 401 | Access Token 过期 |
| `40104` | 401 | 会话已被撤销（改密、撤权、禁用租户后立即失效） |
| `40300` | 403 | 无权限 |
| `40400` | 404 | 资源不存在（也用于未匹配路由） |
| `40900` | 409 | 冲突 |
| `40901` | 409 | 不能解绑最后一个登录方式 |
| `42900` | 429 | 登录或 MFA 尝试过于频繁 |
| `50000` | 500 | 内部错误，message 固定为 `internal server error` |
| `50001` | 500 | MFA 绑定确认失败 |
| `50300` | 503 | 依赖不可用（鉴权快照缺失、幂等服务异常） |

payload 层自行返回裸状态码、不带信封：`428` 表示缺通道或 key 过期需重新握手，`400` 表示密文/AAD/报文格式错误，`409` 表示 sequence 重放，`413` 表示超出体积上限，`503` 表示通道数已满。

## CORS

允许来源精确匹配 `CORS_ALLOWED_ORIGINS` 中的条目，命中时回写：

```text
Access-Control-Allow-Origin: <origin>
Access-Control-Allow-Credentials: true
Access-Control-Allow-Headers: Authorization, Content-Type, X-Request-ID, Idempotency-Key, X-Payload
Access-Control-Expose-Headers: X-Request-ID, Content-Disposition, X-Payload
Access-Control-Allow-Methods: GET, POST, PUT, DELETE, OPTIONS
```

`/mcp` 额外允许 `MCP-Protocol-Version` 头。预检请求返回 204。

相关页面：[MCP Server](/keel/docs/mcp/)、[LLMs.txt](/keel/docs/llms-txt/)、[常见问题](/keel/docs/faq/)。
