---
title: 模块化分层
description: 业务模块 7 文件约定中每个文件的职责、新增模块时的组织方式，以及这样切分的原因。
---

每个业务模块是一个 Go package，固定由 7 个文件组成。约定固定，是为了让"新增一个模块"变成
可预测的复制与填充，而不是每次重新设计分层。

## 7 个文件

以 `server/internal/modules/system/position/` 为例（最小完整模块，426 行）：

| 文件 | 行数 | 职责 | 允许 import |
| --- | --- | --- | --- |
| `model.go` | 32 | 聚合、过滤器、分页结果的纯数据结构 | 仅 `time` |
| `repository.go` | 17 | Repository 接口声明（端口） | `context` 与同模块子包 |
| `gorm_repository.go` | 97 | Repository 的 GORM 实现（适配器）+ 模型转换 | `gorm`、`persistence`、`platform/database` |
| `service.go` | 81 | 用例编排、业务规则、事务边界 | `apperror`、同模块、注入的接口 |
| `dto.go` | 71 | 请求/响应结构与显式 `Normalize` / `Validate` | `apperror`、`validate` |
| `handler.go` | 116 | HTTP 解析、调用 service、写响应 | `gin`、`ginutil`、`response`、`datascope` |
| `routes.go` | 12 | 路由挂载 | `gin` |

### `model.go` — 领域模型

只放数据，不放行为。三个典型类型：

```go
package position

import "time"

// Position is the job title aggregate root.
type Position struct {
	ID        int64
	TenantID  int64
	Code      string
	Name      string
	Sort      int
	Status    string
	CreatedBy int64
	UpdatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Filter narrows the position listing query.
type Filter struct {
	Status   string
	TenantID int64
	Keyword  string
	Page     int
	PageSize int
}

// Page carries one page of positions.
type Page struct {
	Items []Position
	Total int64
}
```

模块的聚合类型与 `persistence` 里的 GORM 模型**是两个类型**。前者是模块的公开契约，
后者是表结构。转换发生在 `gorm_repository.go` 的 `toPosition` / `Create` 里。

这样做的收益：改表结构不会波及 service 与 handler；模块的聚合可以带 `OrgName`、
`RoleNames` 这类派生字段（见 `user/model.go` 的 `UserRow`），而模型表不需要冗余列。

### `repository.go` — 端口

一个接口，方法签名只使用模块自己的类型与 Go 标准库。

```go
package position

import (
	"context"

	"keel/server/internal/modules/system/options"
)

// Repository persists positions and their user assignments.
type Repository interface {
	Options(ctx context.Context, tenantID int64, query options.Query) ([]options.View, error)
	List(ctx context.Context, filter Filter) (Page, error)
	Create(ctx context.Context, entry *Position) error
	Update(ctx context.Context, entry Position) error
	CountAssignments(ctx context.Context, tenantID, positionID int64) (int64, error)
	Delete(ctx context.Context, tenantID, id int64) error
}
```

同一个文件里通常还会声明**跨模块能力接口**。`user/repository.go` 声明了五个：

```go
type Transactor interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type SessionRevoker interface {
	RevokeUserSessions(ctx context.Context, userID int64, reason string) error
}

type PolicyReloader interface {
	EnqueueReload(ctx context.Context, tenantID int64) error
}

type Passwords interface {
	HashPassword(password string) (string, error)
	VerifyPassword(password, encoded string) bool
	ValidatePassword(password string, minLength int) error
	MinLength() int
}

type MFAResetter interface {
	ResetMFA(ctx context.Context, userID int64) error
}
```

这是依赖倒置的关键：模块声明"我需要什么能力"，`app` 层提供实现。
`user` 模块因此不需要 import `platform/auth`。

### `gorm_repository.go` — 适配器

实现上述接口，是模块里唯一接触 SQL 的文件。三个固定模式：

**1. 连接池通过 `uow` 感知事务**

```go
func (r *GormRepository) conn(ctx context.Context) *gorm.DB {
	if tx, ok := uow.Tx(ctx); ok {
		return tx.WithContext(ctx)
	}
	return r.db.WithContext(ctx)
}
```

只要调用方在 `WithinTx` 内，`conn` 就自动复用同一个事务。

**2. 错误统一过 `database.DBError`**

```go
func (r *GormRepository) Create(ctx context.Context, entry *Position) error {
	row := model.Position{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			TenantID: entry.TenantID, CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		Code: entry.Code, Name: entry.Name, Sort: entry.Sort, Status: entry.Status,
	}
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return database.DBError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}
```

`DBError` 把 `gorm.ErrRecordNotFound` 映射为 `NotFound`，把唯一键冲突映射为 `Conflict`，
把外键错误映射为 `Invalid`，其余原样上抛。

**3. 每个查询显式带 `tenant_id`**

```go
query := r.db.WithContext(ctx).Model(&model.Position{}).Where("tenant_id = ?", filter.TenantID)
```

即使 PostgreSQL RLS 已经在数据库层限制可见行，代码里仍然显式写 `tenant_id`：
RLS 是兜底，不是唯一防线。两处都写，任何一处配置失误都不会造成跨租户读取。

### `service.go` — 用例

承载业务规则、校验顺序、事务边界。不接触 `gin`，不接触 SQL。

```go
// Create adds one position.
func (s *Service) Create(ctx context.Context, actor Actor, input Input) (int64, error) {
	if err := input.Normalize(); err != nil {
		return 0, err
	}
	if err := input.Validate(); err != nil {
		return 0, err
	}
	entry := Position{
		TenantID: actor.TenantID, Code: input.Code, Name: input.Name, Sort: input.Sort,
		Status: input.Status, CreatedBy: actor.UserID, UpdatedBy: actor.UserID,
	}
	if err := s.repo.Create(ctx, &entry); err != nil {
		return 0, err
	}
	return entry.ID, nil
}
```

涉及多表写入时用注入的 `Transactor`：

```go
// user/service.go 的 Create（节选）
if err := s.tx.WithinTx(ctx, func(ctx context.Context) error {
	if err := s.repo.ValidateOrgs(ctx, actor.TenantID, []int64{*input.OrgID}); err != nil {
		return err
	}
	if err := s.repo.ValidateRoles(ctx, actor.TenantID, input.RoleIDs); err != nil {
		return err
	}
	if err := s.repo.Create(ctx, &entry); err != nil {
		return err
	}
	if err := s.repo.ReplaceRoles(ctx, actor.TenantID, entry.ID, input.RoleIDs); err != nil {
		return err
	}
	if len(input.RoleIDs) > 0 {
		return s.policy.EnqueueReload(ctx, actor.TenantID)
	}
	return nil
}); err != nil {
	return 0, database.DBError(err)
}
```

`Actor{TenantID, UserID}` 是 service 的入参，不是从 `gin.Context` 里现取的。
这样 service 可以在定时任务、MCP 工具、测试里被调用，而不需要伪造 HTTP 请求。

### `dto.go` — 请求与响应

对外形状与校验规则集中在这里。**不使用 struct tag 校验**，每个 DTO 暴露显式的
`Normalize()` 或 `Validate()` 方法。

```go
// Input is the create/update payload for a position.
type Input struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Sort   int    `json:"sort"`
	Status string `json:"status"`
}

// Normalize reproduces the legacy body decoding contract: a payload without a
// code or name is rejected as an undecodable body, then both fields are
// trimmed before the pattern check.
func (in *Input) Normalize() error {
	if in.Code == "" || in.Name == "" {
		return apperror.Invalid("invalid request body")
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	return nil
}

// Validate checks the code shape and lifecycle status in place.
func (in *Input) Validate() error {
	if !codePattern.MatchString(in.Code) || in.Name == "" {
		return apperror.Invalid("invalid position code or name")
	}
	if in.Status == "" {
		in.Status = validate.StatusEnabled
	}
	return validate.Status(in.Status)
}
```

显式方法的价值在错误优先级：`Normalize` 先做"解不出来就算坏 body"，`Validate` 再做业务规则，
`service` 最后做需要查库的规则。三段顺序稳定，同样的输入永远返回同一个错误。

`View` 是响应结构，`toView` 是转换函数（放在 `handler.go` 或 `dto.go`）。

### `handler.go` — HTTP 适配

只做四件事：解析请求、取 principal、调用 service、写响应。

```go
func (h *Handler) Create(c *gin.Context) {
	if _, ok := h.dataScope.RequireAllDataScope(c); !ok {
		return
	}
	var input Input
	if !ginutil.BindJSON(c, &input) {
		return
	}
	id, err := h.svc.Create(c.Request.Context(), h.actor(c), input)
	if err != nil {
		response.Fail(c, err)
		return
	}
	response.Created(c, IDView{ID: id})
}
```

`response.Fail` 会从 `apperror.Error` 里取 HTTP 状态与业务码，其他错误一律 500。
handler 里不写 `if err != nil { c.JSON(500, ...) }` 这类分支。

数据范围在 handler 层解析（因为它是 HTTP 请求上下文的一部分），但通过
`ScopeFilter` 结构传给 repository，不在 SQL 里现算。

### `routes.go` — 路由表

一个方法，把 URL 与 handler 方法对应起来。

```go
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/positions", h.List)
	api.GET("/positions/options", h.Options)
	api.POST("/positions", h.Create)
	api.PUT("/positions/:id", h.Update)
	api.DELETE("/positions/:id", h.Delete)
}
```

模块不自己创建 `gin.RouterGroup`、不挂鉴权中间件。这两件事由 `app` 层负责，
保证所有模块的鉴权路径完全一致。

## 为什么这样切

**1. 一次修改只动一个文件类别。**

改字段校验 → `dto.go`；改查询条件 → `gorm_repository.go`；改事务范围 → `service.go`；
改 URL → `routes.go`。不需要在 handler / service / dao 三层里同步修改同一个逻辑。

**2. 依赖方向可以机械检查。**

`model.go` 只依赖 `time`，`repository.go` 只依赖 `context`，
`service.go` 不出现 `gin` 与 `gorm`。这些都可以用 grep 验证，不需要读代码。

**3. 模块可独立测试。**

`service` 依赖接口，测试里传入 fake repository；`gorm_repository` 依赖 `*gorm.DB`，
测试里传入真实数据库。`role/service_test.go` 与 `menu/model_test.go` 就是这两种风格的例子。

**4. 新增模块的边界是固定的。**

不是"7 个文件必须存在"，而是"7 个关注点必须有归属"。`audit` 因为还要挂中间件，
多了 `middleware.go`；`file` 因为有多存储后端，多了 `storage/` 与 `scanner/` 子包；
`aiintegration` 没有持久化，因此没有 `model.go` / `repository.go`。
偏离约定时，偏离的理由本身就写清了模块的特殊性。

## 下一步

完整的模块创建流程（含迁移、API 注册、菜单授权）见
[新增一个业务模块](/keel/guide/add-module/)。
