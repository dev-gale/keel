---
title: 认证：为什么不用 JWT
description: Keel 的不透明双 Token 模型：签发、轮换、重放检测、security_version 即时失效与会话上限。
---

## 结论先说

Keel 不使用 JWT。Access Token 与 Refresh Token 都是 **256-bit 不透明随机串**：

```go
// server/internal/platform/auth/token/token.go
// NewToken returns a 256-bit URL-safe random token.
func (m *Manager) NewToken() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}
```

Token 本身不携带任何信息。所有身份、租户、角色、版本号都从服务端存储读取：

| Token | 存储位置 | 内容 | TTL |
| --- | --- | --- | --- |
| Access | Redis `auth:access:<hmac>` | principal 快照 JSON | 15 分钟 |
| Refresh | PostgreSQL `auth_refresh_tokens` | **仅 HMAC-SHA256 哈希** | 7 天 |

两处都只存哈希：

```go
// token.go
// Hash returns the hex HMAC-SHA256 of token under the server secret.
func (m *Manager) Hash(token string) string {
	mac := hmac.New(sha256.New, m.secret)
	_, _ = mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}
```

用 HMAC 而不是裸 SHA-256，是为了让数据库被拖走后无法离线比对字典口令
——没有 `AUTH_HASH_SECRET` 就无法计算哈希。

## 为什么不用 JWT

| 维度 | JWT | Keel 的做法 |
| --- | --- | --- |
| 撤销 | 签名有效即放行，需额外维护黑名单 | 删除 Redis key 即失效，无需黑名单 |
| 权限变更 | 要等 Token 过期或缩短 TTL | `security_version` 变化，下一次请求即失效 |
| 泄漏影响面 | 令牌内含租户、角色、过期时间 | 令牌只是一串随机字节，泄漏后无法离线解析 |
| 多会话治理 | 需自建"已签发列表" | 会话表本身就是列表，支持"当前 10 个会话"页面 |
| 重放检测 | 无内建机制 | generation + `used_at` + `replaced_by_id` |

不透明 Token 的代价是每次请求要查一次 Redis。Keel 接受这个代价：
Redis GET 在本项目的延迟预算内（见 [可观测性](/keel/guide/observability/) 的延迟基线），
而"改密后旧的 Token 还能用 15 分钟"是不可接受的安全缺口。

## 双 Token 模型

```text
POST /api/v1/auth/login
  → Set-Cookie: keel_refresh=<256bit>; HttpOnly; Path=/api/v1/auth; SameSite=Lax
  → Body: { "access_token": "<256bit>", "access_expires_at": "...", "profile": {...} }

Authorization: Bearer <access_token>      # 业务请求，15 分钟
POST /api/v1/auth/refresh                 # 携带 Cookie 换取新的一对
```

Refresh Token 走 HttpOnly Cookie，并且把 `Path` 限定为 `/api/v1/auth`：

```go
// server/internal/platform/auth/handler.go
func (h *Handler) setRefreshCookie(c *gin.Context, value string, expires time.Time) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: h.cfg.CookieName, Value: value, Path: "/api/v1/auth", Expires: expires,
		MaxAge: int(time.Until(expires).Seconds()), HttpOnly: true, Secure: h.cfg.CookieSecure,
		SameSite: h.sameSiteMode(),
	})
}
```

`Path=/api/v1/auth` 让浏览器只在调用 `/api/v1/auth/refresh`、`/api/v1/auth/logout`
时附带这个 Cookie，业务请求不会携带。这缩小了 XSS 与 CSRF 能触碰的范围。

Access Token 存在前端内存里（不落 localStorage），页面刷新时用 Cookie 换一次新的。

## 三层 TTL

```yaml
auth:
  access_ttl: 15m              # Access Token 生存期
  refresh_ttl: 168h            # 单个 Refresh Token 生存期（7 天）
  session_absolute_ttl: 720h   # 会话绝对上限（30 天），不可续期
  max_sessions_per_user: 10    # 单用户并发会话上限
```

三者关系：

```text
会话创建 ──────────────────────────────────── 30 天（绝对上限，到期必死）
  refresh#0 (7 天)
      └─ refresh#1 (7 天, generation=1)
            └─ refresh#2 (7 天, generation=2) ...
                 └─ 每次 access 15 分钟
```

`SessionAbsoluteTTL` 是硬上限：无论怎么刷新，会话到 30 天就结束。
`RefreshTTL` 是单个 Refresh Token 的上限，每次使用都会签发新的。
`AccessTTL` 决定业务请求查 Redis 的窗口。

签发时 Access 的过期时间会被会话上限截断：

```go
// server/internal/platform/auth/session/cache.go
func (s *Service) newAccessToken(sess model.AuthSession, profile Profile, roles []string, super bool) (accessToken, error) {
	raw, err := s.tokens.NewToken()
	expires := time.Now().Add(s.cfg.AccessTTL.Duration)
	if sess.AbsoluteExpiresAt.Before(expires) {
		expires = sess.AbsoluteExpiresAt
	}
	...
}
```

否则一个 29 天 23 小时创建的会话会拿到一个活过会话上限的 Access Token。

## 轮换

每次 refresh 都生成新记录，旧记录被标记为已用并指向新记录：

```go
// server/internal/platform/auth/session/service.go
newRaw, record, err := s.createRefreshToken(sess, refresh.Generation+1, now)
if err != nil {
	return err
}
if err := tx.Create(record).Error; err != nil {
	return err
}
if err := tx.Model(&refresh).Updates(map[string]any{
	"used_at": now, "replaced_by_id": record.ID,
}).Error; err != nil {
	return err
}
```

对应表结构：

```go
// server/internal/persistence/user.go
type AuthRefreshToken struct {
	Base
	TenantID     int64      `json:"-"`
	SessionID    int64      `json:"session_id"`
	TokenHash    string     `json:"-"`
	Generation   int        `json:"generation"`
	ExpiresAt    time.Time  `json:"expires_at"`
	UsedAt       *time.Time `json:"used_at"`
	RevokedAt    *time.Time `json:"revoked_at"`
	ReplacedByID *int64     `json:"-"`
}
```

整段在一个事务里，并对会话行加锁（`clause.Locking{Strength: "UPDATE"}`），
避免并发 refresh 产生两条 generation 相同的链。

`generation` 是有用的：它把一条 Refresh Token 链变成可审计的序列。
如果你在生产里看到同一个会话的 generation 跳跃，说明有中间令牌没被使用就被轮换了。

## 重放检测

已使用或已撤销的 Refresh Token 再次出现，**整个会话立即被撤销**：

```go
// server/internal/platform/auth/session/service.go（Refresh 内）
if refresh.UsedAt != nil || refresh.RevokedAt != nil {
	return revoke("refresh_token_replay", ErrRefreshReplay)
}
```

`revoke` 会调用 `revokeOne` 撤销会话、清空 Redis 中的 Access Token、
写入 `auth:revoked:<hash>` 标记，并投递 outbox 事件做后续清理。

为什么必须撤销整个会话而不是只拒绝这次请求：Refresh Token 被使用两次，
只有两种可能——要么合法的客户端重放了，要么攻击者拿到了一份副本。
两种情况下都无法区分谁是合法方，因此把整条链作废，让真正的用户重新登录。

对应的 Prometheus 指标是 `auth_refresh_replays_total`，`deploy/prometheus-alerts.yml`
里有 `RefreshTokenReplayDetected` 告警规则。任何非零增量都值得调查。

## security_version 即时失效

用户表与租户表各有一个 `security_version` 列：

```go
// server/internal/persistence/user.go
type User struct {
	...
	SecurityVersion   int64      `json:"-"`
	...
}
```

会话在创建时把当时的版本号快照进 `auth_sessions.user_sv` 与 `tenant_sv`，
同时写进 Access Token 的 Redis 记录。每次请求比对：

```go
// server/internal/platform/auth/session/cache.go（Authenticate 内）
keys := []string{userVersionKey(info.UserID), tenantVersionKey(info.TenantID), sessionVersionKey(info.SessionID)}
expected := []int64{info.UserSV, info.TenantSV, 0}
cached, err := s.redis.MGet(ctx, keys...).Result()
...
for i, value := range cached {
	if value != nil && value != strconv.FormatInt(expected[i], 10) {
		return empty, ErrSessionRevoked
	}
}
```

三个版本号语义不同：

| key | 递增来源 | 效果 |
| --- | --- | --- |
| `sv:user:<id>` | 撤销该用户会话（改密、管理员强制下线、`RevokeUserSessions`） | 该用户所有会话失效 |
| `sv:tenant:<id>` | 撤销该租户全部会话（租户禁用、批量下线） | 该租户所有会话失效 |
| `sv:session:<id>` | 登出、会话被撤销 | 单个会话失效 |

用户级的递增就发生在 `RevokeUsersSessions` 里——撤销会话与 bump 版本号在同一个事务：

```go
// server/internal/platform/auth/session/revoke.go
if err := tx.Unscoped().Model(&model.User{}).Where("id IN ?", ids).
	UpdateColumn("security_version", gorm.Expr("security_version + 1")).Error; err != nil {
	return err
}
revoked, err := revokeBatch(tx, "user_id = ANY(CAST(? AS text)::bigint[])", reason, time.Now(), int64Array(ids))
```

两件事同事务的意义：如果只删 Redis key 而不递增版本号，
一个已经被读取但尚未返回的 in-flight 请求仍会带着旧 Token 通过校验。
版本号是最后一道闸门，且它在数据库里提交，不依赖 Redis 的删除是否成功。

缓存未命中时回落到数据库读一次，并缓存 60 秒（`securityCacheTTL`）；
数据库里查不到行（用户被禁用或删除、租户被禁用或过期）同样判定为会话失效：

```go
// server/internal/platform/auth/session/cache.go
err := db.Select("security_version").Where("id = ? AND status = 'enabled'", info.UserID).First(&user).Error
...
err := db.Select("security_version").Where(
	"id = ? AND status = 'enabled' AND (expires_at IS NULL OR expires_at > now())", info.TenantID,
).First(&tenant).Error
```

注意查询条件里带 `status = 'enabled'`：账号被禁用的瞬间，版本号还没变，
但查询查不到行，同样返回 `ErrSessionRevoked`。这省掉了一次显式的 `UpdateColumn`。
Redis 里有值就完全不查库——这是热路径，不能每次都打 PostgreSQL。

这解决了 JWT 最麻烦的问题：改密码之后旧 Token 还能用多久。答案是"下一次请求"。

## 会话上限与治理

单用户最多 10 个会话，超出时**踢掉最旧的**而不是拒绝登录：

```go
// server/internal/platform/auth/session/service.go
if err := s.enforceSessionLimit(txCtx, sess, s.cfg.MaxSessionsPerUser-1); err != nil {
	return err
}
```

用户可以在"账户安全"页面看到自己的所有会话（设备名、IP、User-Agent、最后活跃时间、
是否当前会话），并逐个撤销。对应的接口是：

```text
GET    /api/v1/auth/sessions
DELETE /api/v1/auth/sessions/:id
POST   /api/v1/auth/logout
```

管理员还可以通过用户模块强制下线：

```text
POST /api/v1/users/:id/revoke-sessions
```

这条路径会同时撤销会话、清 Redis、并递增 `security_version`，
防止在撤销瞬间有 in-flight 请求带着旧 Token 通过。

## 撤销的两条路径

撤销不是单点操作，需要同时处理三层状态：

```text
1. PostgreSQL：auth_sessions.revoked_at、auth_refresh_tokens.revoked_at
2. Redis：删除 auth:access:<hash>、写 auth:revoked:<hash>
3. security_version：sv:user / sv:tenant 递增
```

第 2 步失败不能让撤销失败（PostgreSQL 已提交），因此写入 outbox 事件
`session.purge_redis`，由 outbox worker 重试：

```go
// server/internal/app/app.go
outboxWorker := outbox.NewWorker(outboxRepo, map[string]outbox.Handler{
	outbox.SessionPurgeRedis: authService.HandleSessionPurge,
	outbox.AuthzReload:       authzService.HandleReload,
	outbox.DictInvalidate:    dictService.HandleInvalidate,
}, outbox.WorkerOptions{Metrics: metrics, Logger: logger})
```

如果 outbox 也清不掉，最后一道保险是 `security_version`：
即使 Redis 里还有一个活的 Access Token，版本比对会拒绝它。
`maintainSessions` 每 5 秒检查待清理事件数并暴露为 `session_revoke_pending` 指标，
每分钟做一次对账（`reconcilePublications`）。

## 相关配置

```yaml
auth:
  hash_secret: ""            # 必填，≥32 字符，用于 token HMAC
  access_ttl: 15m
  refresh_ttl: 168h
  session_absolute_ttl: 720h
  max_sessions_per_user: 10
  cookie_name: "keel_refresh"
  cookie_secure: false       # 生产必须 true（HTTPS）
  cookie_same_site: "lax"    # 跨站前端需要 "none" + Secure
  login_max_failures: 5
  login_window: 1m
  password_min_length: 12
```

口令存储用 Argon2id（`m=64MB, t=3, p=2`）。登录失败 5 次 / 1 分钟窗口会限流，
并且对不存在的用户也会执行一次哈希比对（`dummyHash`），避免通过响应时间枚举账号。

## 相关页面

- 授权如何与认证衔接：[权限：Casbin 三级授权](/keel/guide/rbac/)
- 传输层加密如何保护 Token：[应用层加密](/keel/guide/payload/)
- 登录日志如何落库：[统一审计日志](/keel/guide/audit/)
