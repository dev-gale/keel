---
title: 模块化分层
description: 业务模块内模型、仓储、服务、HTTP 和装配的职责，以及模块间的依赖与事务边界。
---

业务模块是一个 Go package。以 `server/internal/modules/system/position/` 为例，按关注点划分文件，而不是按目录分散同一业务。模块不要求凑满固定数量的文件。

| 文件 | 职责 |
| --- | --- |
| `model.go` | 领域对象、查询条件、分页结果、必要的操作人标识 |
| `repository.go` | 仓储与跨模块依赖的窄接口，不引用 HTTP 或 GORM |
| `gorm_repository.go` | 实现仓储，做 SQL 查询、表模型转换和数据库错误映射 |
| `service.go` | 用例、状态转换、查库校验与事务边界 |
| `dto.go` | JSON 输入输出投影，显式 `Normalize` / `Validate` |
| `handler.go` | 从请求取参数与 principal、解析数据范围、调用用例、写响应 |
| `routes.go` | 把方法、路径和 handler 对应起来 |
| `module.go` | 显式连接仓储、服务和 handler，接收明确的外部依赖 |

## 数据模型与仓储

`persistence` 保存跨模块共享的 GORM 映射；模块的领域模型是不同的类型，可以携带用户列表所需的 `OrgName`、`RoleNames` 等投影，不必把这些列冗余写入业务表。模块仓储实现负责转换两者。

仓储使用 API 的普通数据库连接池。调用方通过 `WithinTx` 开启事务时，具备事务写入的仓储复用 `uow.Tx(ctx)`，例如：

```go
func (r *GormRepository) conn(ctx context.Context) *gorm.DB {
    if tx, ok := uow.Tx(ctx); ok {
        return tx.WithContext(ctx)
    }
    return r.db.WithContext(ctx)
}
```

`database.DBError` 将未找到、唯一键冲突和外键错误映射为相应业务错误。列表显式应用状态、关键词和分页；GORM 模型按软删条件查询，手写 SQL 也应保留该条件。

接口授权与记录可见性分开处理：`platform/datascope` 根据角色和组织解析范围，仓储在适用的读写操作中使用范围条件。列表有过滤而详情和写操作没有，是典型的越权边界遗漏；对整类设置操作可直接要求 `all`，不要把未解析到范围当作全量。详见[组织数据范围](/keel/guide/rbac/#组织数据范围)。

## 服务依赖与事务

`service.go` 不接触 Gin 或 SQL。用户身份来自 handler 设置的 `Actor`，不是从客户端提交的 JSON 取值。模块通过窄接口描述所需能力，例如：

```go
type Transactor interface {
    WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type SessionRevoker interface {
    RevokeUserSessions(ctx context.Context, userID int64, reason string) error
}

type PolicyReloader interface {
    EnqueueReload(ctx context.Context) error
}
```

用户模块用这种方式声明会话撤销、策略更新、密码校验等能力，由组合层提供适配器。涉及多表写入时，把关系校验、数据修改和 outbox 入队放在同一事务；事务失败一起回滚，广播或缓存失效只在提交后触发。用 fake 仓储和依赖测试服务规则，不需要伪造 HTTP 请求。

## DTO、handler 与路由

DTO 先归一化输入，再校验不需查库的字段；例如先去掉名称首尾空白，再检查编码、非空和状态枚举。服务执行依赖业务数据的后续校验。handler 将错误交给 `response.Fail`，保留统一响应信封，不自行拼接 500 响应。JSON 响应从 `View` 输出，而不是直接序列化持久化对象。

模块用 `RegisterRoutes` 声明业务端点。组合层确定分组和中间件顺序：例如先注册 payload 握手、再对 API 组应用 payload，账户路由单独处理认证，受保护业务路由先认证再查 Casbin。模块不自行跳过这些边界。

## 显式装配与代码归属

`app.Run` 管理配置、数据库、Redis 和生命周期；`app/router.go` 构建公共路由与安全边界；按域的装配（例如 `app/system.go`、`app/basic.go`）将模块接进去。普通路由、DTO、内置任务或事件处理器改动在所属模块完成；新增子模块才修改所在域清单，新顶层域或公共安全边界变化才改中央入口。任务与 outbox 事件由所属模块声明，组合层合并并检查重复键；不使用 `init()` 自动挂载或运行时扫描。

同一用户、字典或审计服务可同时供 REST 与 MCP 使用，不要为入口各构造一套状态。需改跨模块调用契约时，提供方与使用方共同评审。新表、菜单、接口登记随模块迁移，基线保持冻结；API 启动不执行 DDL。完整示例见[新增一个业务模块](/keel/guide/add-module/)。
