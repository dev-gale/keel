---
title: 目录与模块边界
description: server/internal 的实际分层、每个目录的职责、依赖方向与跨模块调用的正确做法。
---

Keel 的后端不是一个教科书式的 DDD 四目录（`domain/` `application/` `infrastructure/` `interfaces/`），
而是按**部署单元职责**切成五层。理解这五层的边界，比套用某个架构名词更重要。

## 整体结构

```text
keel/
├── server/                       Go 后端
│   ├── cmd/
│   │   ├── api/main.go           服务入口（唯一启动路径）
│   │   └── migrate/main.go       独立迁移命令
│   ├── api/openapi.yaml          接口契约
│   ├── migrations/               版本化 SQL 迁移（000001–000015）
│   │   └── embed.go              //go:embed *.sql
│   └── internal/
│       ├── modules/              业务模块（13 个）
│       ├── platform/             平台能力（10 个包）
│       ├── persistence/          跨模块 GORM 模型
│       ├── app/                  装配与种子
│       ├── config/               配置加载与环境变量覆盖
│       └── shared/               无状态工具（错误、响应、分页、校验）
├── frontend/                     Umi Max + antd 管理端
├── skills/                       Agent 操作技能（SKILL.md）
├── deploy/                       nginx / Dockerfile / prometheus / otel / tempo
├── configs/                      本地与生产示例 YAML
└── website/                      本站
```

## 五层职责

### 1. `server/internal/modules/` — 业务模块

13 个业务模块，每个模块一个 package，统一 **7 个文件**：

```text
modules/
├── system/
│   ├── user/       用户
│   ├── role/       角色
│   ├── menu/       菜单
│   ├── api/        API 注册表
│   ├── org/        组织架构
│   ├── position/   职位
│   ├── tenant/     租户
│   └── options/    下拉选项共享查询（非完整模块，2 个文件）
├── basic/
│   ├── audit/      审计日志
│   ├── dictionary/ 字典
│   ├── file/       文件（含 storage/ 与 scanner/ 子包）
│   └── job/        定时任务
└── aiintegration/  llms.txt / Skills / MCP（无 model/repository 层）
```

模块是**唯一**可以直接写 PostgreSQL 查询、定义 HTTP handler 的地方。

### 2. `server/internal/platform/` — 平台能力

10 个包，每个都有一个明确的横切关注点：

| 包 | 职责 |
| --- | --- |
| `auth` | 登录、会话、Token 签发与校验、MFA、OIDC、验证码 |
| `authz` | Casbin 策略构建、决策、热更新 |
| `database` | 连接池、租户连接管理、迁移执行、错误归一化 |
| `datascope` | 数据范围（all / org / org_children / self）解析 |
| `middleware` | RequestID、Recovery、CORS、请求日志 |
| `observability` | Prometheus 指标、OTel 追踪、HTTP 插桩 |
| `outbox` | 事务后事件投递与重试 |
| `payload` | 应用层加密传输 |
| `redis` | Redis 客户端与指标 Hook |
| `uow` | 工作单元与 `AfterCommit` 钩子 |

平台包**不含业务规则**。`authz` 知道"怎么判定"，不知道"用户模块怎么改角色"。

### 3. `server/internal/persistence/` — 跨模块模型

GORM 模型的唯一定义处。`user.go`、`role.go`、`menu.go`、`api.go`、`org.go`、
`position.go`、`tenant.go`、`dictionary.go`、`file.go`、`job.go`、`log.go`、`base.go`。

这里只放**表结构映射**，不放查询逻辑、不放业务方法。模块内的 `gorm_repository.go`
负责把 `model.User` 转成模块自己的 `User` 聚合。

模型必须跨模块共享，是因为 Casbin 策略构建要跨 4 张表联查、审计要写 `sys_logs`、
`datascope` 要读角色与组织——这些都不属于任何单一模块。

### 4. `server/internal/app/` — 装配与种子

`app.go` 是**唯一知道全部模块**的地方：它按顺序构造每个 repository → service → handler，
挂载中间件与路由组，注册 outbox handler 与定时任务。

```go
// app.go 中的装配顺序（节选）
authService := auth.NewService(db, redisClient, cfg.Auth, cfg.Features, metrics, logger)
authzService := authz.NewService(db, redisClient, logger, metrics)
scopeResolver := datascope.NewResolver(db)
auditService := auditmodule.NewObservedService(logger, auditmodule.NewGormRepository(db), metrics)

protected := api.Group("")
protected.Use(auth.RequireAuth(authService), authzService.Middleware())

userRepo := user.NewGormRepository(db)
userService := user.NewService(userRepo, userRepo, sessionRevokerAdapter{authService},
    policyReloaderAdapter{authzService}, passwordAdapter{cfg.Auth.PasswordMinLength},
    mfaResetterAdapter{authService}, logger)
user.NewHandler(userService, scopeResolver).RegisterRoutes(protected)
```

注意 `sessionRevokerAdapter` / `policyReloaderAdapter` / `passwordAdapter` 这类适配器：
模块用**自己的小接口**声明依赖（`SessionRevoker`、`PolicyReloader`、`Passwords`），
`app` 层把平台服务包装成满足该接口的形状。这样 `user` 模块不 import `platform/auth`。

同目录还有：

- `seed.go`：创建 `super_admin` 角色、`headquarters` 组织、管理员账号、字典、定时任务
- `health.go`：`/health/live` 与 `/health/ready`
- `ops.go`：`/metrics` 与 pprof 的独立监听与 Bearer 鉴权
- `adapters.go`：上述适配器定义

### 5. `server/internal/shared/` — 无状态工具

`apperror`（错误码与 HTTP 映射）、`response`（统一响应信封）、`pagination`、`validate`、
`ginutil`（`BindJSON` / `ParseID` / `Actor`）、`contextx`（principal 与 request id 的 context 载体）。

它们不 import 任何其他内部包，因此可以被任何层引用。

## 依赖方向

规则只有一条且被严格保持：

```text
modules  ─────▶  platform
   │                 │
   │                 ▼
   └────────────▶  persistence
   │
   ▼
 shared  ◀── platform, modules, app

app  ─────▶  modules, platform, persistence, config
```

具体约束：

- `modules/*` 可以 import `platform/*`、`persistence`、`shared/*`
- `platform/*` 可以 import `persistence`、`shared/*`、`config`，**不能** import `modules/*`
- `persistence` 只 import `gorm`
- `shared/*` 不 import 上述任何层
- **模块之间不互相 import**

最后一条有唯一的受控例外：`aiintegration` 引用 `system/user`、`basic/audit`、`basic/dictionary`
的 **Service 类型**，因为它要把它们的只读方法暴露成 MCP 工具。
`system/{role,api,position}` 引用 `system/options`（一个纯查询辅助包）。

如果你在自己的模块里想 import 另一个业务模块，先确认是否是"只读聚合视图"这一种场景；
否则应该在 `app` 层组合，或把共享查询下沉到 `persistence` + `options` 这类辅助包。

## 怎么判断代码该放哪

| 你想做的事 | 正确位置 |
| --- | --- |
| 新增一张业务表与它的 CRUD | `modules/<group>/<name>/`，见 [新增一个业务模块](/keel/guide/add-module/) |
| 新增一张表的 GORM 映射，且要多模块读 | `persistence/` |
| 新增一个通用中间件（如签名校验） | `platform/middleware/` |
| 新增一类横切能力（如对象存储抽象） | `platform/<新包>/` |
| 新增一个错误码 | `shared/apperror/` |
| 新增一个定时任务实现 | `modules/basic/job/` + `app/app.go` 的 `registerJobs` |
| 装配新模块 | `app/app.go` |

## 前端的位置

前端只有路由与页面组件，**没有权限判断逻辑**：菜单由后端通过 `/api/v1/auth/me`
下发（`000015` 迁移灌入四个顶级菜单与 13 个子项），前端按 `path` 渲染。
新增菜单项意味着改数据库 + 授权，而不是改前端常量。

## 下一步

- 每个文件的职责与 7 文件约定的由来：[模块化分层](/keel/guide/architecture/)
- 照着写第一个模块：[新增一个业务模块](/keel/guide/add-module/)
