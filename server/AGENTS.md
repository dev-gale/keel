# Keel 后端设计规范

先从[根索引](../AGENTS.md)选对应业务技能。下列路径相对 server/。约定和实现不一致时先查受影响代码与测试，不按旧文档重写整个模块。

## 一次业务变更要经过哪些边界

以 `internal/modules/system/menu/` 为例：

1. **接口**：先改 `api/modules/menu.yaml` 对应操作、请求/响应和错误定义，检查 `api/openapi.yaml` 引用。路径参数在 Gin 中写 `:id`，在 OpenAPI 中写 `{id}`，注册数据必须匹配 Gin 的方法及路径。不要在主文件重复维护模块 schema。
2. **输入/输出**：`dto.go` 分开声明 Input 与 View，JSON 用 snake_case。需要区分未提供与 false/0 时用指针，例如 `MenuInput.VisibleValue`。新 DTO 手写 `Validate() error`；沿用既有 `Normalize()` 时检查其是否已同时校验。优先用 `internal/shared/validate` 的 Code、Status、IDs 等。禁止 binding/validate 反射标签或引入标签校验库。
3. **HTTP**：`routes.go` 声明方法与路径，`handler.go` 用 `ginutil.ParseID`、`BindJSON`、`Actor`，失败即返回。BindJSON 只解码。把 `c.Request.Context()`、可信操作者与输入传给用例；不信任客户端提交的用户、审计人或权限。显式转换 View，不直接返回持久化行。
4. **用例**：`service.go` 维护业务不变量、事务、错误语义；`model.go` 放领域对象与纯算法。例：菜单移动必须同时验证父链、防环和类型变化后的直接子项。非 HTTP 调用也要经过同样的业务检查。跨模块依赖用窄接口，适配见 `internal/app/adapters.go`，不要形成包循环。
5. **持久化**：`repository.go` 定义端口，`gorm_repository.go` 负责 GORM、领域映射及数据库错误转换。复用 `internal/persistence`，不要从 handler 操作数据库。用占位参数和白名单排序，明确零值更新、空集合、软删条件和确定性排序；列表关联批量取，避免逐行查询。
6. **装配**：普通接口留在模块内。新模块经 `module.go` 构造，在 `internal/app/system.go` 的 registerSystem 或 `basic.go` 的 newBasic/registerRoutes 接入。AI 入口单独在 `aiintegration.go`。不要为普通 CRUD 修改 Run。平台和 AI 模块的现有边界优先于机械套用文件名。

## 安全与一致性（必须）

- `internal/app/router.go` 的 buildRouter 区分健康/公开资源、账户、RequireAuth + Casbin 业务组。Gin 创建路由时固定中间件链。业务接口默认走 protected；不要为调试放宽授权。账户、下载票据、MCP 等按现有专项契约处理。verifyRouteRegistry 检查路由登记，不证明角色可用。
- 在[数据库规范](migrations/AGENTS.md)要求的增量迁移中维护菜单、按钮、API 与关联；单独核对角色授予、数据范围、缓存失效和会话撤销。遵照已有 [RBAC](../docs/modules/keel-authz/SKILL.md) 和 [数据范围](../docs/modules/keel-datascope/SKILL.md)，列表总数、详情和写入都检查范围。
- 使用模块现有 WithinTx 或 [UoW](../docs/modules/keel-uow/SKILL.md)。仓储显式接收事务或从 txCtx 取 Tx，不能在事务中退回外层连接。可重试副作用通过[事务事件](../docs/modules/keel-outbox/SKILL.md)同事务写入，消费幂等。仅提交后执行的内存回调不能替代可靠投递。
- 使用 `shared/apperror` 区分 Invalid、Unauthorized、Forbidden、NotFound、Conflict、Internal。`shared/response` 返回 code/message/data/request_id；OK=200，Created=201，OKNoData=200 无 data。分页用 `shared/pagination.Parse`，页码从 1 开始，默认 20，上限 100，返回 PageData。树和选项按实际接口，不强套分页。
- 认证用[服务端会话](../docs/modules/keel-session/SKILL.md)，不引入 JWT。请求上下文使用 `internal/shared/contextx`；日志不写原始请求体、口令、Cookie、令牌或密钥。保留追踪、审计和错误恢复。

## 验收

从 server/ 运行 `gofmt -l .`（应无输出）、`go vet ./...`、`go test ./...`。先测所改包，再测 `go test ./api ./internal/app`。至少覆盖合法输入、边界值、无权/跨范围、回滚和副作用；并发行为用 `go test -race` 指定包。外部依赖仅使用[隔离测试配置](../CONTRIBUTING.md)。
