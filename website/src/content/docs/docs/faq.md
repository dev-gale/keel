---
title: 常见问题
description: 端口冲突、迁移失败、payload 加密报错、MCP 连不上、登录被锁与 CORS 的排查路径
---

以下问题都能在代码里找到对应机制，按给出的顺序排查通常三步内定位。

## 启动相关

### 启动报 `listen tcp :8080: bind: address already in use`

API 端口被占用。`HTTP_ADDR` 默认 `:8080`，先确认谁在监听：

```bash
lsof -nP -iTCP:8080 -sTCP:LISTEN
```

改端口而不是杀进程：

```bash
HTTP_ADDR=':8081' make dev-server
```

`CORS_ALLOWED_ORIGINS` 与前端 dev server 的代理目标要跟着改。metrics（`127.0.0.1:19090`）与 pprof（`127.0.0.1:6060`）是独立端口，冲突时分别报 `metrics server failed` 或 `pprof server failed`。

### 启动报 `auth.hash_secret must contain at least 32 characters`

`AUTH_HASH_SECRET` 未设置或过短。环境变量只覆盖**非空值**，设成空串不会生效，YAML 里的空串会原样进入校验：

```bash
export AUTH_HASH_SECRET="$(openssl rand -hex 32)"
export MFA_ENCRYPTION_KEY="$(openssl rand -hex 32)"
```

同类错误还有 `auth.mfa.encryption_key must contain at least 32 characters`（MFA 开启时必填）、`admin.password is required to initialize the admin account`（全新库首次启动必须有口令）、`database.runtime_dsn is required for multi-tenant production`。完整规则见[配置项参考](/keel/docs/configuration/)。

### 启动报 `protected route <METHOD> <path> is not registered in sys_apis`

新加了受保护路由但没写 `sys_apis` 行。启动时 `verifyRouteRegistry` 比对 Gin 路由与数据库登记表，未登记直接退出。

写一条迁移插入 API 行，或临时用管理端「API 管理」补录：

```sql
INSERT INTO sys_apis (tenant_id, method, path, name, group_name, status)
VALUES (1, 'GET', '/api/v1/your-path', '你的接口', '你的分组', 'enabled');
```

反之，`sys_apis` 里有记录但没对应路由只会打 warning（`API registry entry has no matching route`）。`GET /api/v1/files/:id/download` 是唯一豁免项。

## 迁移失败

### `schema_migrations.dirty` 为真，服务拒绝启动

迁移在事务内失败会留下 dirty 标记。先看当前状态：

```bash
psql "$DATABASE_DSN" -c "select version, dirty from schema_migrations"
```

常见原因：

- **迁移账号无法绕过 RLS**。`000014`、`000015` 依赖 `SET LOCAL row_security = off` 读取全量历史，必须用 `DATABASE_DSN` 指定的账号，不能用受 RLS 约束的 `keel_runtime`。
- **`000015` 报 `navigation seed incomplete: missing menus ...`**。库里有被软删的父菜单，导致子节点被跳过。这是完整性断言，需要先处理数据再重试。
- **`000014` 锁超时**。该迁移对三张日志表加 `ACCESS EXCLUSIVE` 锁，需要业务写入暂停窗口。

确认失败语句已手工补齐后，才把标记置回干净：

```sql
UPDATE schema_migrations SET dirty = false;
```

否则先 `make verify-restore` 验证备份，再考虑重建。回滚方式与 no-op down 的迁移清单见[数据库迁移](/keel/docs/migrations/)。

## payload 加密

### 所有业务接口返回 428

`428 Precondition Required` 来自 payload 层，含义是「没有有效通道」，不是鉴权失败。三种原因：

| 原因 | 判断 | 处理 |
| --- | --- | --- |
| 没握手 | 直接调 `/api/v1/*`，未走 `/auth/payload-key` | 先握手拿 `key_id` |
| key 过期 | 握手超过 300 秒 | 重新握手 |
| 多实例漂移 | 间歇性 428，单实例正常 | 负载均衡按 `key_id` 粘滞 |

`key_id → 通道` 存在**发起握手的那个实例内存**里，其他实例解不开。前端在 `ttl_seconds - 15` 秒处主动换 key，并在收到 428 时丢弃当前通道重新握手。

payload 层的其他拒绝码是裸状态码、不带 JSON 信封：`400`（密文/AAD/报文格式错）、`409`（sequence 重放）、`413`（超体积）、`503`（通道数达 4096 上限）。

### 加密接口返回 400，日志里没有业务错误

AAD 绑定了 `key_id / method / URI / Authorization / Idempotency-Key`。以下改动都会让解密失败并返回 400：

- 查询参数顺序或编码变化（URI 必须与签名时完全一致）；
- 握手后更换了 Access Token；
- 用 4 段格式（空体 proof）发带 body 的请求，或反之；
- `Content-Type` 不是 `application/octet-stream` 却发了密文 body。

GET 也必须带 proof tag；带体请求的明文是 `Content-Type 值 + \n + 原始 body`，漏掉那行同样解不开。协议细节见[API 参考](/keel/docs/api/)。

## 登录与会话

### 登录报 `too many login attempts`（429）

登录限流同时按 IP 与账号计数，三个 Redis 键：

```text
auth:login:rl:<ip>:<username>
auth:login:rl:user:<username>
auth:login:rl:ip:<ip>
```

阈值是 `login_max_failures`（默认 5），窗口 `login_window`（默认 1m），登录成功清除计数。等窗口过期，或清理对应键：

```bash
redis-cli DEL "auth:login:rl:user:admin"
```

最常见的误锁原因是部署在反向代理后但没配 `TRUSTED_PROXIES`：`c.ClientIP()` 取到代理 IP，所有用户共用同一个 `auth:login:rl:ip:*` 计数。

### 登录成功但接口立刻返回 40104 `session_revoked`

`security_version` 机制生效：改密、撤销角色、禁用租户会递增用户或租户的版本号，所有旧 Access Token 立即失效（`auth_sessions.user_sv` / `tenant_sv` 不匹配）。

这是预期行为。重新登录即可。若整批用户同时被踢，检查是否有批量改角色或改租户状态的运维操作，可用 `GET /api/v1/logs?type=login&result=denied` 排查。

### 忘记管理员密码

管理员由启动种子创建，若已存在则不会重复创建，因此改 `ADMIN_PASSWORD` 后重启**不会**重置密码。需要用具备 `DATABASE_DSN` 权限的账号直接更新 `sys_users.password_hash`，哈希由项目自身的密码函数生成。

## MCP 与 llms.txt

### MCP 连不上或返回 415 / 403

`/mcp` 有五道前置检查，按顺序命中：

| 现象 | 原因 | 修复 |
| --- | --- | --- |
| `401` + `authentication required` | 缺 `Authorization: Bearer` | 加令牌 |
| `415` + `-32600` | `Content-Type` 不是 `application/json` | 改请求头 |
| `400` + `unsupported protocol version` | `MCP-Protocol-Version` 头给了但不支持 | 去掉该头或改成 `2025-06-18` |
| `403` 裸状态码 | `Origin` 头不在 `CORS_ALLOWED_ORIGINS` | 加来源或去掉 Origin |
| `202` 无响应体 | 请求没带 `id`，被当成通知 | 加 `id` 字段 |
| `-32602` + `invalid tool arguments` | 传了未定义的参数 | 解码是严格模式，删掉多余字段 |

`GET /mcp` 返回 405 是正常的，只支持 POST。工具结果的 `text` 字段是 JSON 字符串，需要再解析一次。详见 [MCP Server](/keel/docs/mcp/)。

### `/llms.txt` 里新接口落到「其他」分组

分组来自 `sys_apis.group_name`，且该表只在**启动时**读一次。新增 API 行后必须重启才会反映到分组标题；路由清单本身实时，所以能看到路径但没标签，就是分组元数据缺失或未重启。见 [LLMs.txt](/keel/docs/llms-txt/)。

## CORS 与前端

### CORS 预检失败或 Cookie 不生效

来源必须**精确匹配**，比较的是完整 origin（含协议与端口）：

```yaml
app:
  cors_allowed_origins: ["http://localhost:8000", "https://admin.example.com"]
```

带尾斜杠、`127.0.0.1` 与 `localhost` 都算不同源，需要分别写。环境变量覆盖时用逗号分隔。

Cookie 方面：

- 生产 `AUTH_COOKIE_SECURE=true` 且必须走 HTTPS，否则浏览器不保存 Refresh Cookie；
- 跨站场景 `AUTH_COOKIE_SAME_SITE=none`，此时必须同时 `secure=true`；
- `/auth/refresh` 额外校验 `Origin` 是否命中 `CORS_ALLOWED_ORIGINS`（允许完整 origin、裸 host、scheme+host 三种写法），不匹配返回 403 `origin is not allowed`。

### 生产反向代理下 AI 三件套 404

`/api/` 之外的 `/llms.txt`、`/mcp`、`/health/*` 是独立路径，需要各自配置转发到后端。只反代 `/api/` 会让这三个入口 404。

## 其他

### 顶栏下拉菜单的二级项没有图标

ProLayout `BaseMenu` 的 `hasIcon` 只对 level 0 生效，Keel 已通过 `menuItemRender` 重建标题节点补偿（`0.3.1` 起）。若仍无图标，检查菜单数据的 `icon` 字段是否为空——迁移只回填空值，不覆盖运维配置。

### 上传成功但下载 404 / 403

下载走票据流程，有两道门槛：

1. **扫描状态**：下载端点只对 `scan_status = clean` 的文件放行，`pending_scan` 或 `infected` 会被拒。`SCANNER_ENGINE=noop` 时上传即标记 clean；用 clamav 需等扫描完成，或开 `SCANNER_INLINE=true` 同步扫描。
2. **票据授权**：先用 `POST /api/v1/files/:id/download-ticket` 换票据，再带票据访问下载端点。

下载端点不登记 `sys_apis`（授权由签发票据的接口承担），因此在「API 管理」里看不到它是正常的。

### 需要什么版本的 PostgreSQL 和 Redis

推荐 PostgreSQL 19（CI 与镜像都用 19），最低 16。Redis 8。Go 1.27+、Node.js 22+。

相关页面：[配置项参考](/keel/docs/configuration/)、[API 参考](/keel/docs/api/)、[数据库迁移](/keel/docs/migrations/)、[MCP Server](/keel/docs/mcp/)。
