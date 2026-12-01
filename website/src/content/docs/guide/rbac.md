---
title: 权限：Casbin 三级授权
description: 角色 → 菜单 → API 三级模型定义、策略来源的四表联查、outbox 驱动的热更新链路与决策缓存。
---

## 三级授权是什么

Keel 的授权链是四张表联查的结果：

```text
sys_user_roles          谁拥有哪个角色
      ↓
sys_role_menus          角色被授予哪些菜单
      ↓
sys_menu_apis           菜单关联哪些 API
      ↓
sys_apis                API 的 method + path
      ↓
Casbin 策略：p, r:<roleID>, <path>, <method>
```

"三级"指中间的三次跳转：用户 → 角色 → 菜单 → API。
菜单是授权的**中间锚点**，不是装饰品——它同时决定前端可见性和后端可达性，
避免"前端看不到入口但接口能调"的割裂。

## 模型定义

Casbin 模型内联为 Go 常量，不读外部 `.conf` 文件：

```go
// server/internal/platform/authz/service.go
const casbinModel = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && keyMatch2(r.obj, p.obj) && (r.act == p.act || p.act == "*")
`
```

逐行解释：

- `r = sub, obj, act`：一次判定输入主体、对象（路由）、动作（HTTP 方法）
- `e = some(where (p.eft == allow))`：白名单模型，没有任何策略命中即拒绝
- `g(r.sub, p.sub)`：支持角色继承。策略主体是 `r:<roleID>`，请求主体是 `u:<userID>`，
  `g` 把两者连起来
- `keyMatch2(r.obj, p.obj)`：支持 `:id` 形式的路径参数。
  策略 `/api/v1/users/:id` 能匹配 `/api/v1/users/42`
- `(r.act == p.act || p.act == "*")`：允许策略声明"任意方法"

主体/对象的编码约定在加载时确定：

```go
for _, row := range userRoles {
	enforcer.AddNamedGroupingPolicy("g", "u:"+strconv.FormatInt(row.UserID, 10),
		"r:"+strconv.FormatInt(row.RoleID, 10))
}
for _, row := range policies {
	enforcer.AddNamedPolicy("p", "r:"+strconv.FormatInt(row.RoleID, 10), row.Path, row.Method)
}
```

前缀 `u:` 与 `r:` 是必须的——否则用户 ID 与角色 ID 都是数字，`g` 会混淆。

## 策略来源

策略从两张查询里构建，一次全量，在 `RepeatableRead` 只读事务里完成：

```go
// server/internal/platform/authz/service.go（build）
var userRoles []userRoleRow
var policies []policyRow
if err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
	if err := tx.Table("sys_user_roles ur").
		Select("ur.user_id, ur.role_id").
		Joins("JOIN sys_roles r ON r.id = ur.role_id").
		Where("r.status = 'enabled' AND r.deleted_at IS NULL").
		Scan(&userRoles).Error; err != nil {
		return err
	}
	return tx.Table("sys_role_menus rm").
		Select("rm.role_id, a.path, a.method").
		Joins("JOIN sys_roles r ON r.id = rm.role_id").
		Joins("JOIN sys_menus mn ON mn.id = rm.menu_id").
		Joins("JOIN sys_menu_apis ma ON ma.menu_id = mn.id").
		Joins("JOIN sys_apis a ON a.id = ma.api_id").
		Where("r.status = 'enabled' AND r.deleted_at IS NULL AND mn.status = 'enabled' AND mn.deleted_at IS NULL AND a.status = 'enabled' AND a.deleted_at IS NULL").
		Scan(&policies).Error
}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}); err != nil {
	return nil, err
}
```

几个刻意的设计：

- **`RepeatableRead`**：两张查询必须看到同一个快照，否则可能加载出"用户有角色但策略缺失"的中间态
- **`ReadOnly`**：策略构建永远不该写库
- **普通运行连接**：从当前实例的业务表读取完整策略；加载策略不需要迁移账号或 DDL 权限
- **`status = 'enabled' AND deleted_at IS NULL`**：四条链路上任何一环被禁用，授权即消失。
  禁用角色不用清 `sys_role_menus`，禁用菜单不用清 `sys_menu_apis`

## 启动加载

`authzService.Start` 在路由挂载前执行，失败即启动失败：

```go
// server/internal/app/app.go
if err := authzService.Start(ctx); err != nil {
	return fmt.Errorf("start authorization: %w", err)
}
```

```go
// authz/service.go
func (s *Service) Start(ctx context.Context) error {
	if err := s.Reload(ctx, false); err != nil {
		return err
	}
	go s.watch(ctx)
	return nil
}
```

顺序很关键：先加载策略再监听 HTTP。如果反过来，服务会在策略为空时接收请求，
而那段时间所有非超管请求都会 403。

## 热更新链路

改一个角色的菜单授权，需要让**所有实例**都看到新策略。链路分三段：

```text
1. 写方（事务内）
   更新 sys_role_menus
   + INSERT outbox_events(kind = 'authz.reload')

2. 事务提交后
   INCR authz:version            ← 全局版本号
   PUBLISH authz:reload <version>

3. 各实例
   Pub/Sub 收到版本号 → catchUp(version) → 增量刷新
   20 秒轮询兜底
   超过 300 秒未全量 → 强制全量刷新
```

写方的入口是 `EnqueueReload`，它要求必须在一个事务里：

```go
// authz/service.go
func (s *Service) EnqueueReload(ctx context.Context) error {
	if _, ok := uow.Tx(ctx); !ok {
		return uow.ErrNoTransaction
	}
	if err := outbox.NewRepository(s.db).Enqueue(ctx, outbox.Event{
		Kind: outbox.AuthzReload, Payload: []byte("{}"),
	}); err != nil {
		return err
	}
	uow.AfterCommit(ctx, func() {
		reloadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), reloadTimeout)
		defer cancel()
		_ = s.Reload(reloadCtx, false)
	})
	return nil
}
```

三段保护缺一不可：

- **outbox 事件**：如果进程在提交后、广播前崩溃，outbox worker 会重试
  `HandleReload`，事件不会丢
- **`uow.AfterCommit`**：事务回滚时绝不广播，避免"策略没变但所有实例都刷了一遍"
- **`context.WithoutCancel`**：HTTP 请求结束后仍能完成刷新，不因客户端断开而中断

版本号与广播：

```go
// authz/service.go
const (
	reloadChannel = "authz:reload"
	versionKey    = "authz:version"
	reloadTimeout = 5 * time.Second
)

func (s *Service) publishReload(ctx context.Context) error {
	version, err := s.redis.Incr(ctx, versionKey).Result()
	if err != nil {
		return fmt.Errorf("bump authz version: %w", err)
	}
	if err := s.redis.Publish(ctx, reloadChannel, version).Err(); err != nil {
		return fmt.Errorf("publish authz reload: %w", err)
	}
	return nil
}
```

订阅与兜底：

```go
// authz/service.go（watch）
pubsub := s.redis.Subscribe(ctx, reloadChannel)
defer pubsub.Close()
channel := pubsub.Channel()
ticker := time.NewTicker(20 * time.Second)
defer ticker.Stop()
for {
	select {
	case <-ctx.Done():
		return
	case message, ok := <-channel:
		...
		if version, err := strconv.ParseInt(message.Payload, 10, 64); err == nil {
			_ = s.catchUp(ctx, version)
		}
	case <-ticker.C:
		version, _ := s.redis.Get(ctx, versionKey).Int64()
		if time.Now().Unix()-s.lastFull.Load() > 300 {
			_ = s.refresh(ctx, version, true)
		} else {
			_ = s.catchUp(ctx, version)
		}
	}
}
```

三层容错对应三种故障：

| 故障 | 兜底机制 | 最坏延迟 |
| --- | --- | --- |
| Pub/Sub 消息丢失 | 20 秒轮询 `authz:version` | 20 秒 |
| 增量追赶一直失败 | 300 秒后强制全量刷新 | 300 秒 |
| Redis 完全不可用 | 内存快照继续服务（见下） | 无影响 |

## 决策缓存

每次 `Enforce` 都要走 Casbin 的匹配器，成本不低。Keel 在每个策略快照上挂一层 map 缓存：

```go
// authz/service.go
type decisionKey struct {
	userID        int64
	method, route string
}

type policySnapshot struct {
	enforcer *casbin.Enforcer
	policies map[string]methodPatterns
	mu       sync.RWMutex
	cache    map[decisionKey]bool
}

func (s *policySnapshot) decide(key decisionKey, metrics *observability.Metrics) (bool, error) {
	s.mu.RLock()
	allowed, cached := s.cache[key]
	s.mu.RUnlock()
	if metrics != nil {
		metrics.AuthzCacheLookup(cached)
	}
	if cached {
		return allowed, nil
	}
	start := time.Now()
	allowed, err := s.enforce("u:"+strconv.FormatInt(key.userID, 10), key.route, key.method)
	if metrics != nil {
		metrics.ObserveEnforce(time.Since(start))
	}
	if err == nil {
		s.mu.Lock()
		if len(s.cache) < 50_000 {
			s.cache[key] = allowed
		}
		s.mu.Unlock()
	}
	return allowed, err
}
```

三个要点：

- **缓存挂在快照上，不挂在 Service 上**。策略一换，整个快照（含缓存）被丢弃，
  不会出现"策略更新了但缓存还是旧的"
- **上限 50,000 条**。达到上限后不再写入，退化为每次都 `Enforce`。
  使成员数或路由数增长时的缓存占用仍有上限
- **缓存 `false` 也要存**。拒绝结果同样值得缓存，否则攻击者可以反复请求未授权路由触发 `Enforce`

`authz_cache_total{result="hit|miss"}` 与 `authz_enforce_duration_seconds`
两个指标可以直接告诉你缓存命中率与 miss 时的 `Enforce` 耗时。

## 超管直通

`super_admin` 角色的用户在 `Authorize` 里直接放行，不进 Casbin：

```go
// authz/service.go
func (s *Service) Authorize(ctx context.Context, method, path string) error {
	principal, ok := contextx.PrincipalFrom(ctx)
	if !ok {
		return apperror.Unauthorized("authentication required")
	}
	if principal.IsSuper {
		return nil
	}
	...
}
```

`IsSuper` 在签发 Access Token 时算好（`IsSuper(profile.Roles)`），
存在 Redis 的 principal 快照里，请求期直接读，不查库。

超管直通是有意为之：`grantSuperAdminMenus` 在每次启动把全部菜单授予 `super_admin`，
但"全部菜单"只是当前已知的菜单。如果新增了菜单而超管因为策略未刷新被拒绝，
运维会陷入"需要权限才能给自己授权"的死循环。直通消除了这个风险。

代价是超管行为不产生 `authz_cache_total` 的 miss 记录——这是可接受的，
超管的生产流量占比极低。

## 授权中间件

```go
// authz/service.go
func (s *Service) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := s.Authorize(c.Request.Context(), c.Request.Method, c.FullPath()); err != nil {
			response.Fail(c, err)
			return
		}
		c.Next()
	}
}
```

用 `c.FullPath()` 而不是 `c.Request.URL.Path`：前者是路由模板（`/api/v1/users/:id`），
后者是实际路径（`/api/v1/users/42`）。策略里存的是模板，必须用模板来匹配。

业务分组的挂载位置在 `app/router.go`：

```go
protected := api.Group("")
protected.Use(auth.RequireAuth(authService), authzService.Middleware())
```

顺序是认证在前、授权在后——授权需要 principal 才能判断。

## 故障时的行为

`Authorize` 对 Redis 故障的处理是刻意的：

```go
// During a Redis outage the in-memory snapshot remains usable. A known
// reload failure must be repaired before serving authorization decisions.
version, _ := s.redis.Get(ctx, versionKey).Int64()
if err := s.catchUp(ctx, version); err != nil {
	return apperror.New(apperror.CodeUnavailable, 503, "authorization service unavailable")
}
snapshot := s.snapshot.Load()
if snapshot == nil {
	return apperror.New(apperror.CodeUnavailable, 503, "authorization service unavailable")
}
```

- `s.redis.Get` 的错误被**忽略**（`version` 保持 0）。Redis 挂了，`catchUp(0)`
  会因为 `0 <= s.version.Load()` 而立即返回成功，继续用内存快照服务。
  这是正确的失败模式：授权数据是只读快照，不依赖 Redis 存活
- 但如果**已知有一次刷新失败**（`needsReload` 为真），`catchUp` 会尝试修复并返回错误，
  此时拒绝服务。宁可不服务，也不用可能过期的策略
- 快照本身为空（启动失败后走到这里）返回 503，不是一个空策略允许所有人

## 与前端的关系

`/api/v1/auth/me` 的用户 profile 包含下列字段；前端用它们决定导航、路由与按钮的可见性：

```json
{
  "user": { "id": 1, "username": "admin", "nickname": "超级管理员" },
  "roles": ["super_admin"],
  "permissions": ["system:user:create", "system:user:update"],
  "menus": [ { "code": "dashboard", "path": "/dashboard" } ]
}
```

`menus` 决定侧边栏渲染什么，`permissions`（来自按钮型菜单的 `perm_code`）
决定按钮是否显示。两者都是后端根据 `sys_role_menus` 算出来的，
前端只做展示。这样即使有人改了前端代码强行显示按钮，接口仍然返回 403。

## 组织数据范围

Casbin 决定「能否调用接口」，`platform/datascope` 决定「接口能访问哪些数据」。有菜单或 API 权限不代表可以读写整张表；用户、组织、日志等接口在各自的查询或写操作中应用数据范围。

| `data_scope` | 可访问数据 |
| --- | --- |
| `all` | 当前实例内的全部相关记录，仍须通过接口授权和业务校验 |
| `self` | 本人；只有组织条件的查询不会因此获得组织访问权 |
| `org` | 当前用户所属组织 |
| `org_children` | 所属组织及其组织树中的后代 |
| `custom_org` | 角色上显式授权的组织（`sys_role_orgs`），不会仅凭父组织自动扩大到全部下级 |

多个启用角色的范围取并集；`all` 覆盖其他范围。没有匹配的本人或组织条件时，不把空范围当作全量。文件接口另按文件所有权等资源规则校验。用非 `super_admin` 角色分别测试可见记录、越范围读写和空范围；超管由角色而不是固定用户或角色 ID 决定。

## 相关页面

- 认证与会话如何提供 principal：[认证：为什么不用 JWT](/keel/guide/auth/)
- 新增模块时怎么配授权：[接入管理端与角色授权](/keel/guide/add-module/#4-接入管理端与角色授权)
- 授权变更如何被审计：[统一审计日志](/keel/guide/audit/)
