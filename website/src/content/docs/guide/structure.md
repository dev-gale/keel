---
title: 目录与模块边界
description: server/internal 的四层结构、各层职责、依赖方向、13 个业务模块与 10 个平台包，以及新增代码该放哪。
---

`server/internal` 有四个真正承担架构角色的层：`modules`、`persistence`、`platform`、`app`。另有 `shared`（无状态工具）与 `config`（配置加载）两个横切包，它们不构成层。

理解这四层的边界，比套用某个架构名词更重要：Keel 不是教科书式的 DDD 目录，而是按**部署单元职责**切分。

## 四层职责

| 层 | 目录 | 一句话职责 | 允许依赖 |
| --- | --- | --- | --- |
| 业务模块 | `modules/` | 定义 HTTP handler、业务规则与 SQL 查询 | `platform`、`persistence`、`shared` |
| 持久化层 | `persistence/` | 只放跨模块共享的 GORM 表映射与基础结构体 | 仅 `gorm` |
| 平台能力 | `platform/` | 认证、授权、加密、连接池、指标等横切能力 | `persistence`、`shared`、`config` |
| 装配层 | `app/` | 构造并连接所有模块，挂中间件与路由 | 以上全部 + `config` |

一句话总结各层的"不知道"：模块不知道别的模块；平台包不知道业务规则；`persistence` 不知道查询逻辑；`app` 什么都知道，所以只有它能做连接。

## 13 个业务模块

每个模块是一个 Go package，内部固定为 handler / service / repository 三段，模块间**不互相 import**。

| 分组 | 模块 | 职责 |
| --- | --- | --- |
| `system` | `user` | 用户增删改查、改密、角色分配、会话撤销 |
| `system` | `role` | 角色、Casbin 策略、数据范围、菜单授权 |
| `system` | `menu` | 菜单树、按钮权限、菜单-API 关联 |
| `system` | `api` | `sys_apis` 注册表，同时是 `llms.txt` 与 Casbin 的数据源 |
| `system` | `org` | 组织架构与树形结构 |
| `system` | `position` | 职位 |
| `system` | `tenant` | 租户生命周期、套餐、跨租户策略重载 |
| `system` | `options` | 下拉选项聚合查询，辅助包（2 个文件，无独立路由） |
| `basic` | `audit` | `sys_logs` 写入队列、查询、保留期清理 |
| `basic` | `dictionary` | 字典类型与字典项，带 Redis 版本化缓存 |
| `basic` | `file` | 上传下载、票据、扫描（含 `storage/` 与 `scanner/` 子包） |
| `basic` | `job` | 定时任务定义、调度、Redis 锁、执行历史 |
| — | `aiintegration` | `llms.txt`、Skills、MCP，无 model / repository 层 |

`aiintegration` 特殊：它不拥有任何表，只把别人的只读能力暴露给 Agent，因此没有 `model.go` 与 `gorm_repository.go`。

## 10 个平台包

| 包 | 职责 | 为什么在平台层 |
| --- | --- | --- |
| `auth` | 登录、会话、Token 签发校验、MFA、OIDC、验证码 | 多个模块都要"当前是谁"，且它依赖 Redis 与会话表 |
| `authz` | Casbin 策略构建、决策缓存、热更新 | 授权是全局判定，不属于任何业务模块 |
| `database` | 连接池、租户连接、迁移执行、错误归一化 | 所有模块共用一套连接与租户绑定 |
| `datascope` | 数据范围解析（all / org / org_children / self） | 查询前统一收窄条件，与业务无关 |
| `middleware` | RequestID、Recovery、CORS、请求日志 | 纯 HTTP 层能力 |
| `observability` | Prometheus 指标、OTel 追踪、HTTP 插桩 | 横切所有请求 |
| `outbox` | 事务后事件投递与重试 | 保证"改数据"与"改策略"的一致性 |
| `payload` | 应用层加密传输（ECDH + HKDF + AES-GCM） | 传输层，与业务无关 |
| `redis` | Redis 客户端与指标 Hook | 基础设施 |
| `uow` | 工作单元与 `AfterCommit` 钩子 | 事务边界与提交后回调 |

平台包**不含业务规则**。`authz` 知道"怎么判定"，不知道"用户模块怎么改角色"；`datascope` 知道"怎么收窄"，不知道"用户表有哪些列"。

## 为什么 persistence 要单独一层

把 GORM 模型放在模块内部看起来更内聚，Keel 没这么做，因为模型本质上是**跨模块的共享词汇**：

- Casbin 策略构建要同时读 `sys_users`、`sys_roles`、`sys_menus`、`sys_apis`、`sys_role_menus`——跨 5 张表，不属于任一模块
- 审计要写 `sys_logs`，而 `sys_logs` 记录的是**其他模块**的操作
- `datascope` 要读角色与组织，才能把数据范围翻译成 SQL 条件
- 租户层要读 `sys_tenants` 判断可用性，而 `tenant` 模块本身也读它

如果模型分散在模块内部，上述代码只能通过 import 别的模块来拿类型，直接破坏"模块间不互相 import"这条底线。放在 `persistence` 后，所有层都可以 import 它，冲突消失。

代价是模型与业务方法分离：`persistence.User` 只有字段与 tag，模块内的 `gorm_repository.go` 负责读写并把行转成模块自己的聚合。这一层**只放结构体与索引定义，不放任何查询**——一旦出现 `db.Where(...)`，说明它该回到模块里。

## 依赖方向

```text
       app
        │
        ├──────────────┬──────────────┐
        ▼              ▼              ▼
     modules ───────▶ platform ─────▶ persistence
        │              │                 │
        └──────────────┴─────────────────┘
                       │
                       ▼
                    shared
```

规则：

- `modules/*` → `platform/*`、`persistence`、`shared/*`
- `platform/*` → `persistence`、`shared/*`、`config`；**不能** import `modules/*`
- `persistence` → 仅 `gorm`
- `shared/*` → 不 import 任何内部包，因此任何层都能引用它
- `app` → 全部
- **模块之间不互相 import**

最后两条有受控例外：`aiintegration` 引用 `system/user`、`basic/audit`、`basic/dictionary` 的 Service 类型（把它们的只读方法暴露成 MCP 工具）；`system/{role,api,position}` 引用 `system/options`（纯查询辅助包）。除这两种形状外，跨模块需求应该下沉到 `persistence` 或在 `app` 层组合。

模块依赖平台服务时，用**自己的小接口**声明需求，`app/adapters.go` 负责把平台服务包装成满足接口的形状：

```go
// 模块侧声明需求，不 import platform/auth
type SessionRevoker interface {
	RevokeUserSessions(ctx context.Context, tenantID, userID int64) error
}

// app 层适配
user.NewService(userRepo, userRepo, sessionRevokerAdapter{authService},
	policyReloaderAdapter{authzService}, passwordAdapter{cfg.Auth.PasswordMinLength},
	mfaResetterAdapter{authService}, logger)
```

这样 `user` 模块单测时不需要启动认证服务，也不需要 Redis。

## 新增模块时放在哪

先判断代码的性质，再决定目录：

| 你要做的事 | 位置 |
| --- | --- |
| 新增业务表与 CRUD | `modules/<group>/<name>/`，参考 [新增一个业务模块](/keel/guide/add-module/) |
| 新增表映射，且别的模块也要读 | `persistence/<table>.go` |
| 新增通用中间件（签名校验、限流） | `platform/middleware/` |
| 新增一类横切能力（对象存储抽象、消息队列） | `platform/<newpkg>/` |
| 新增错误码或响应信封字段 | `shared/apperror/`、`shared/response/` |
| 新增定时任务 | 实现在 `modules/basic/job/`，注册在 `app/app.go` 的 `registerJobs` |
| 新增 Agent 技能 | `skills/<name>/SKILL.md`，不改 Go 代码 |

新增模块的完整清单：

1. `modules/<group>/<name>/` 下建 `model.go`、`repository.go`、`gorm_repository.go`、`service.go`、`handler.go`、`dto.go`、`routes.go`
2. 表结构通过 `server/migrations/` 新增一对 `.up.sql` / `.down.sql`，不写 AutoMigrate
3. 路由在 `RegisterRoutes` 里挂到 `protected` 组，并在 `sys_apis` 注册——**没注册会让进程启动失败**（`verifyRouteRegistry`）
4. 在 `app/app.go` 装配 repository → service → handler
5. 前端菜单通过 `sys_menus` 与 `sys_role_menus` 授权，不改前端常量

第 3 条是强制约束而非约定：启动期的注册表校验保证 `sys_apis`、Casbin 策略与 `llms.txt` 三者始终一致。

## 前端的位置

前端只有路由与页面组件，没有权限判断逻辑。菜单由 `/api/v1/auth/me` 下发，前端按 `path` 渲染；按钮级权限来自菜单下的 API 关联。新增一个页面意味着改数据库与授权，而不是改前端常量表。

## 相关页面

- 每个文件的职责与 7 文件约定的由来：[模块化分层](/keel/guide/architecture/)
- 照着写第一个模块：[新增一个业务模块](/keel/guide/add-module/)
- 授权如何与模块边界配合：[权限：Casbin 三级授权](/keel/guide/rbac/)
