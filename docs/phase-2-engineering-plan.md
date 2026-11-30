# Keel 第二阶段工程化增强计划

- 文档状态：已确认
- 编写日期：2026-11-29
- 适用范围：`server/`、`frontend/`、`deploy/`、`scripts/`、CI 与本地运维配置
- 本次交付：第二阶段实施计划文档；具体里程碑需按批次另行启动
- 项目内文档路径：`docs/phase-2-engineering-plan.md`

## 1. 背景与现状

第一阶段已经完成模块化单体后台框架：

- Go 1.27.4、Gin、GORM、PostgreSQL 19、Redis。
- React、Ant Design 6、ProLayout。
- 不透明双 Token、Refresh 轮换与重放撤销、多会话和强制下线。
- Casbin 内存 RBAC、动态菜单、按钮权限、API 资源登记。
- 用户、角色、菜单、API、组织、职位、日志、字典、文件和定时任务。
- Local、七牛、腾讯 COS 存储适配器。
- 本地真实 PostgreSQL/Redis 集成测试、浏览器 E2E 与 API E2E。
- Prometheus、pprof、OpenTelemetry 接入点、CI 与备份脚本。

当前主要不足：

1. E2E 仍依赖本机手工触发，没有成为远端 CI 的强制门禁。
2. OTel 只有接入点，没有 Collector、Trace 存储、看板和告警闭环。
3. 备份脚本存在，但缺少自动化恢复演练与文件一致性验证。
4. 文件上传后没有恶意内容扫描和隔离状态。
5. 只有密码登录，没有 OIDC/SSO、MFA 和恢复码。
6. RBAC 解决菜单/API 权限，但未限制组织数据范围。
7. 多租户只有字段与功能开关，尚无正式租户身份边界和 RLS 防线。

## 2. 总体目标与原则

### 2.1 目标

按可独立验收的增量，依次完成：

1. CI E2E、可观测性、备份恢复演练。
2. 文件扫描、隔离与复检。
3. OIDC/SSO、TOTP MFA、恢复码。
4. 组织级数据权限。
5. 基础多租户与 PostgreSQL RLS。

### 2.2 约束

- 保持模块化单体和最小 DDD，不引入微服务、服务网格或复杂事件框架。
- 文件扫描复用当前 Go 定时任务和数据库任务表，不为该需求引入 MQ。
- 不使用 JWT 作为系统 Access Token；OIDC 只负责外部身份认证，成功后仍签发系统自己的不透明双 Token。
- Casbin 继续负责菜单/API 权限，DataScope 只负责数据范围，避免重写鉴权体系。
- 所有生产密钥通过外部 Secret 注入，不进入 Git。
- 每一阶段可独立上线、独立回滚，不进行一次性大范围切换。

### 2.3 本阶段不做

- 租户计费、支付、套餐实时扣减和自助注册。
- 完整工作流引擎、审批流和复杂 ABAC 策略语言。
- 微服务拆分、消息队列、Kubernetes 改造。
- 替换现有数据库、缓存、前端框架或会话机制。

## 3. 优先级与里程碑

| 优先级 | 里程碑 | 主要内容 | 可独立上线 |
|---|---|---|---|
| P0 | M1 工程闭环 | CI E2E、OTel/Grafana、备份恢复演练 | 是 |
| P0 | M2 文件安全 | ClamAV、隔离状态、复检任务 | 是 |
| P1 | M3 登录安全 | OIDC、TOTP、恢复码、MFA 管理 | 是 |
| P1 | M4 数据权限 | 组织范围、自定义组织、仅本人 | 是，需充分回归 |
| P2 | M5 多租户加固 | 基础多租户、运行时数据库账号、RLS | 独立上线，最后执行 |

推荐下一轮只实施 M1 + M2，不同时修改认证和权限模型。

## 4. M1：CI E2E、可观测性与备份恢复演练

### 4.1 CI 强制门禁

修改 `.github/workflows/ci.yml`，扩展为：

```text
格式/Lint
  → 单元测试
  → PostgreSQL/Redis 集成测试
  → race
  → 前后端构建
  → 启动真实服务
  → API E2E + 浏览器 E2E
  → 漏洞扫描与报告归档
```

实施内容：

- PostgreSQL 19、Redis 8 使用 CI service container。
- 使用独立测试数据库和 Redis DB，禁止复用开发数据。
- 启动 Gin 后端和前端静态预览或开发服务。
- 安装固定版本 Chromium，运行现有 Playwright E2E。
- 管理员工具账号从 CI Secrets 注入，日志不输出密码、Token 或 Cookie。
- 失败时上传截图、网络错误、浏览器控制台和后端 JSON 日志。
- 后端和前端可并行执行静态检查，真实 E2E 串行执行。
- 跟踪认证、文件、定时任务等关键路径覆盖率，不设置脱离实际的全仓覆盖率门槛。

复用：

- `frontend/tests/e2e/smoke.cjs`
- `frontend/tests/e2e/api-flow.cjs`
- `server/internal/platform/auth/refresh_integration_test.go`
- `scripts/check.sh`

### 4.2 可观测性闭环

新增 Compose `observability` profile：

- OpenTelemetry Collector。
- Prometheus。
- Grafana。
- Tempo。
- 后端 OTLP 配置补充 TLS、采样率、超时和关闭开关。

建议新增文件：

- `deploy/otel-collector.yaml`
- `deploy/prometheus.yml`
- `deploy/grafana/datasources.yaml`
- `deploy/grafana/dashboards/admin-overview.json`
- `configs/server.observability.yaml`

修改：

- `server/internal/config/config.go`
- `server/internal/platform/observability/observability.go`
- `compose.yaml`

首批看板：

- API QPS、p95/p99、状态码与错误率。
- PostgreSQL、Redis 可用性及连接池。
- 登录失败、验证码失败、Refresh Token 重放。
- Casbin 重载失败与决策缓存行为。
- 任务失败、锁冲突、跳过次数。
- 文件上传、下载、Provider 错误。

首批告警：

- PostgreSQL 或 Redis 不可用。
- 5xx 比例持续升高。
- p95 延迟持续异常。
- Refresh Token 重放。
- 权限策略重载失败。
- 定时任务连续失败。
- 存储 Provider 连续失败。

约束：指标标签只能使用方法、路由模板、状态码等低基数字段，禁止 URL ID、用户 ID、文件名。

### 4.3 备份恢复演练

复用 `scripts/backup-postgres.sh` 和 `scripts/restore-postgres.sh`，新增：

- `scripts/verify-restore.sh`
- `scripts/check-file-consistency.sh`

流程：

1. 使用 `pg_dump` 自定义格式备份。
2. 生成 SHA-256 与备份元数据。
3. 恢复到独立临时数据库。
4. 执行迁移版本、表数量、管理员/角色/菜单/文件元数据校验。
5. 校验 Local 文件元数据与磁盘对象的一致性。
6. 清理临时数据库。
7. 输出可审计的演练报告。

云存储只提供配置与验收清单：Bucket 版本控制、生命周期、跨区复制、凭证权限和恢复流程，不将真实密钥写入仓库。

### 4.4 M1 验收

- 干净 CI 环境可以完成迁移、集成测试和真实 E2E。
- Grafana 能查看请求指标和真实 Trace。
- 告警测试能触发并恢复。
- 临时数据库恢复演练通过，且不触碰开发库。
- 文件一致性检查能发现缺失对象和孤儿对象。

## 5. M2：文件扫描、隔离与复检

### 5.1 文件状态机

在 `sys_files` 增加：

- `scan_status`
- `scan_engine`
- `scan_signature_version`
- `scanned_at`
- `scan_duration_ms`
- `scan_result`
- `scan_error`
- `scan_attempts`

状态：

```text
pending_scan → clean       可下载
             → infected    隔离，禁止下载
             → failed      管理员复核，默认禁止下载
```

上传成功后只表示对象与元数据保存成功，不代表可分发。

### 5.2 扫描器边界

建议新增：

```text
server/internal/modules/file/scanner/
├── scanner.go
├── clamav.go
└── noop.go
```

接口职责：流式扫描、超时、结果标准化和引擎元数据返回。

要求：

- ClamAV 通过 Unix Socket 或受限 TCP 地址访问。
- 限制扫描大小、超时和重试次数。
- 扫描失败默认关闭下载，不静默放行。
- 生产环境禁止 NoopScanner；仅测试使用。
- 隔离文件不允许浏览器直接预览。

### 5.3 扫描任务

复用当前 Go 定时任务：

- 注册 `scan_pending_files`。
- 使用 `FOR UPDATE SKIP LOCKED` 分批领取文件。
- 保留 Redis 任务锁，防止多实例重复调度。
- 单批限量并记录扫描指标。
- 支持病毒库升级后的批量复检。

下载约束：

- 普通下载仅允许 `clean`。
- 安全管理员可查看 infected/failed 的元数据，不直接下载隔离样本。
- 上传、扫描、隔离、恢复、复检、删除全部写操作日志。

### 5.4 M2 验收

- EICAR 测试样本被隔离。
- 正常文件扫描后可下载。
- 扫描器不可用时 pending/failed 文件不能下载。
- 多实例不会重复处理同一文件。
- 扫描失败可重试，复检和审计记录完整。

## 6. M3：OIDC/SSO 与 MFA

### 6.1 OIDC 身份映射

新增表：

- `auth_providers`
- `auth_identities`

`auth_identities` 至少包含 Provider、Subject、UserID、租户和唯一约束。

流程：

1. 后端生成 state、nonce、PKCE verifier，存 Redis，短有效期且一次性消费。
2. 跳转标准 OIDC Provider。
3. 回调时校验 Issuer、Audience、签名、Nonce、Redirect URI。
4. 根据 Provider + Subject 查找内部用户。
5. 校验内部用户与租户状态。
6. 必要时进入 MFA 挑战。
7. 成功后创建现有服务端会话，签发不透明双 Token。

默认关闭自动注册；管理员先创建用户，再绑定外部身份。

接口：

```text
GET  /auth/oidc/providers
GET  /auth/oidc/:provider/login
GET  /auth/oidc/:provider/callback
POST /auth/oidc/:provider/link
```

### 6.2 TOTP MFA 与恢复码

新增表：

- `auth_factors`
- `auth_recovery_codes`

要求：

- TOTP 密钥使用服务端密钥加密存储。
- 恢复码仅保存哈希，单次使用。
- 密码正确但需要 MFA 时，只返回 5 分钟一次性挑战，不签发 Access Token。
- 超级管理员可强制要求 MFA。
- 管理员重置 MFA 后撤销目标用户全部会话，并记录安全审计。
- 登录、MFA、恢复码接口统一限流。

接口：

```text
POST   /auth/mfa/setup
POST   /auth/mfa/confirm
POST   /auth/mfa/verify
POST   /auth/mfa/recovery
DELETE /auth/mfa
```

### 6.3 前端

- 登录页增加 OIDC 入口。
- 增加 MFA 挑战页、设置页、恢复码确认与下载。
- 用户安全页展示已绑定身份、MFA 状态和活动会话。
- 管理员用户页支持解除绑定和重置 MFA。

### 6.4 M3 验收

- 错误 state、nonce、TOTP、恢复码不能获得会话。
- OIDC 外部 JWT 不会成为系统 Access Token。
- MFA 重置、用户禁用、外部身份解绑后旧会话及时失效。
- 多标签页刷新、强制下线等既有测试继续通过。

## 7. M4：组织级数据权限

### 7.1 权限模型

角色增加数据范围：

```text
all            全部数据
custom_org     指定组织集合
org            本组织
org_children   本组织及所有下级组织
self           仅本人相关数据
```

新增 `sys_role_orgs` 保存自定义组织范围。

建议新增轻量包：

```text
server/internal/platform/datascope/
├── resolver.go
├── cache.go
└── repository.go
```

Casbin 继续负责菜单/API，DataScope 只负责数据范围。

### 7.2 查询与写入约束

- Repository 同时带租户与 DataScope 条件。
- 查询、详情、创建、修改、删除、导出均校验目标组织与关联 ID。
- 禁止客户端提交范围表达式或直接控制组织集合。
- SQL 使用参数化条件，不拼接客户端字段。
- 超级管理员显式绕过，普通租户管理员不默认全量。
- 角色范围或组织树变更后清理范围缓存并撤销相关会话。

优先覆盖用户、组织、职位、文件和任务；日志查询也按管理范围限制。

### 7.3 前端

- 角色编辑页增加数据范围与组织树。
- 列表展示当前数据范围摘要。
- 无权限时后端必须独立拒绝，不能依赖按钮隐藏。

### 7.4 M4 验收

- 两个组织用户不能通过搜索、ID、修改、删除、下载互访。
- 组织树调整和角色范围调整后权限及时生效。
- 关联 ID 不能绕过范围，例如使用其他组织角色、职位或文件 ID。
- 原有 RBAC 回归测试全部通过。

## 8. M5：基础多租户与 PostgreSQL RLS

本阶段最后实施，不与 SSO/MFA、DataScope 同批上线。

### 8.1 租户身份边界

- 普通用户只能访问当前会话绑定租户。
- 平台管理员通过 `POST /api/v1/auth/switch-tenant` 切换管理目标，不能靠 Query/Body 伪造租户；切换会撤销旧会话并创建目标租户绑定的平台会话。
- 切换租户撤销旧会话并重新签发 Token；平台会话刷新后仍保持目标租户。
- 区分平台管理员与租户管理员。
- 新租户由平台管理员开通，初始化组织、管理员、角色、菜单/API 授权。
- 套餐额度继续预留，不做计费与自动扣减。

### 8.2 关系与缓存隔离

- 为 `user_roles`、`role_menus`、`menu_apis` 等关系增加租户一致性约束。
- 字典、DataScope、会话、文件、任务、日志缓存显式包含租户维度。
- 文件 Object Key、下载、删除、任务目标和日志查询全部执行双租户测试。
- 不允许通过跨租户关联 ID 建立关系。

### 8.3 RLS 双层防线

采用“应用查询条件 + RLS”：

- 迁移账号与运行时账号分离。
- 运行时账号无 Owner/BypassRLS 权限。
- 核心租户表启用并 `FORCE ROW LEVEL SECURITY`。
- 每个事务使用 `SET LOCAL app.tenant_id`。
- GORM 连接池不得复用上一事务的租户上下文。
- 平台跨租户管理使用独立受控路径，普通业务不得复用。
- 缓存不能只依赖 RLS，Key 仍需包含租户。

### 8.4 M5 验收

- 两个租户通过列表、IDOR、关联 ID、筛选、文件、任务、日志和缓存均不能互访。
- 即使业务 Repository 漏写 `tenant_id`，RLS 仍阻止跨租户访问。
- 连接池并发测试无租户串线。
- 平台管理员的跨租户操作有独立权限与完整审计。

## 9. 测试矩阵

每个阶段必须补充相应测试，不只验证页面显示。

| 领域 | 必测场景 |
|---|---|
| CI | 干净环境迁移、真实服务启动、失败报告上传 |
| 可观测性 | 低基数标签、告警触发/恢复、Trace 路由命名 |
| 备份 | 校验和、隔离恢复、文件一致性、禁止覆盖开发库 |
| 文件扫描 | EICAR、扫描超时、重试、复检、多实例竞争 |
| OIDC | state/nonce/PKCE、错误 Issuer/Audience、用户绑定 |
| MFA | 错误码、重放、恢复码单次使用、重置后会话撤销 |
| DataScope | 本组织、下级组织、自定义集合、仅本人、关联 ID |
| 多租户 | 双租户 CRUD、文件、任务、缓存、连接池、RLS |
| 回归 | 现有全部 Go、前端和 E2E 测试 |

## 10. 发布与回滚策略

- 每个里程碑独立迁移、独立 Feature Flag、独立发布。
- OIDC/MFA 先对测试角色开放，再逐步扩大。
- DataScope 先以“拒绝并记录”方式灰度，确认无错误配置后再全面启用。
- 文件扫描先只允许 clean 下载；出现异常可暂时关闭新上传，而不是放行未扫描文件。
- RLS 上线前使用影子数据库验证全部 SQL，准备关闭新租户开通的回滚方案。
- 数据迁移必须提供 up/down 或明确的前向修复脚本，禁止依赖 AutoMigrate。

## 11. 推荐执行批次

### 第一批：M1 + M2

工程闭环和文件安全，不改变认证及权限语义，风险最低。

### 第二批：M3

OIDC 与 MFA，保持现有会话模型，重点回归登录、刷新和撤销。

### 第三批：M4

组织数据权限，逐模块开启，避免一次性替换全部查询。

### 第四批：M5

基础多租户与 RLS，使用独立灰度环境和双租户测试。

## 12. 完成定义

只有同时满足以下条件，里程碑才算完成：

1. 数据库迁移、配置模板、后端、前端、测试和运维脚本全部交付。
2. 单元、集成、race、前端构建和真实 E2E 通过。
3. 新增安全边界的负向测试通过。
4. 指标、日志、告警和操作审计可验证。
5. 有明确 Feature Flag、灰度步骤和回滚方案。
6. 无真实密钥、云凭证或测试密码进入仓库。
7. 现有功能无回归，不以编译成功代替业务验收。

## 13. 执行进度（2026-11-29，M1-M5 已交付）

- M1 工程闭环：已实现 CI 真实 E2E、覆盖率与证据归档、内部指标端口、OTel 配置、Prometheus/Grafana/Tempo/Collector、告警规则、备份校验和、隔离恢复与文件一致性演练。
- M2 文件安全：已实现扫描状态机、ClamAV/Noop Scanner、在线上传扫描、定时批量扫描、clean-only 下载、手动复检、管理员权限与 EICAR/超时/并发/失败关闭测试。
- M3 登录安全：已实现 OIDC 发现、Authorization Code + PKCE、state 一次性消费、nonce 校验、身份绑定、TOTP、MFA 一次性挑战、恢复码、管理员重置，并通过服务集成与浏览器 MFA E2E。
- M4 数据权限：已实现组织/下级/自定义/本人范围、Casbin 与 DataScope 分层、用户/组织/文件/任务/日志查询约束、RBAC 配置管理限制、角色数据范围 UI，以及跨组织读写 IDOR 测试。
- M5 多租户与 PostgreSQL RLS：已完成。包含租户编码登录、平台超管开通租户、模板克隆、租户会话绑定、运行时非 Owner 账号、按租户连接池、核心表 FORCE RLS、平台表 RLS、跨租户读写/缺省上下文/连接池并发串线测试、平台管理员专用租户管理边界。


## 14. 多租户与 RLS 运行说明

- 迁移使用 `DATABASE_DSN` 对应的数据库 Owner 账号；应用业务请求使用 `RUNTIME_DATABASE_DSN` 对应的运行时账号。
- 运行时账号必须为 `NOSUPERUSER NOBYPASSRLS`，且不得拥有表，避免 RLS 被 Owner/Bypass 绕过。
- 每个租户使用独立运行时连接池，连接参数固定写入 `app.tenant_id`，不会在共享连接池中串租户。该方式等价于每个事务设置租户上下文，并通过数据库连接隔离实现更强保证。
- 控制路径仅用于认证、登录日志、权限模型构建和平台级租户开通；业务请求按认证会话中的 `tenant_id` 路由。
- 平台租户管理接口仅允许 `super_admin`，租户管理员即使拥有 `all` 数据范围也不能访问平台租户管理。
- 运维初始化：
  - 新建数据库后执行 `deploy/postgres-init.sql`，创建运行时角色和默认权限。
  - 生产环境修改运行时密码，并通过 `RUNTIME_DATABASE_DSN` 注入。
  - CI 会自动创建隔离测试库、运行时角色并执行真实 E2E。

## 15. 官方 Ant Design Pro 前端（已完成）

前端已整体迁移到官方 Ant Design Pro v6 技术栈，替代原 Vite + 手写 Table 布局：

- `@umijs/max` 4、`@ant-design/pro-components` v3、Ant Design 6、React 19。
- ProLayout `mix` 浅色布局，固定顶部栏与侧边栏。
- 所有列表页统一使用 `TablePage`（PageContainer + ProTable），表格内部纵向滚动、固定表头、分页固定底部。
- 新建/编辑统一使用 ModalForm + ProForm；详情使用 ProDescriptions。
- 保留原有不透明双 Token、动态菜单、Casbin 权限和全部后端接口。
- E2E 增加页面无整体滚动、`.ant-table-body` 内部滚动、分页可见，以及 1280×800、1920×1080 双分辨率断言。
- `frontend-legacy/` 已删除；旧 Vite 依赖与 `--legacy-peer-deps` 安装方式已移除。


## 15. 已执行验收证据（2026-11-29）

- `gofmt -l ./cmd ./internal ./migrations`、`go vet ./...`、`go build ./...` 通过。
- `go test -count=1 -race ./...` 通过，覆盖认证、MFA、OIDC、文件扫描、DataScope、RLS 连接池。
- `govulncheck ./...`：No vulnerabilities found。
- 前端 `npm run typecheck`、`npm run lint`、`npm run build` 通过；`npm audit --audit-level=high` 为 0。
- Umi 浏览器 E2E：15 个页面、双标签刷新、MFA 登录、文件安全状态、角色数据范围、租户页面均通过，控制台零错误。
- API E2E：MFA、文件上传/扫描/复检/下载、任务执行、审计、DataScope 的用户/文件/任务/日志跨范围拒绝、租户登录/平台接口拒绝/跨租户读取/平台切换均通过。
- 额外验证：上传幂等键同摘要复用同一条记录，同键不同内容返回 409；批量复检重置扫描状态；管理员重置 MFA 后恢复密码登录；平台切换撤销旧 Token，新会话及 Refresh 均保持目标租户；跨租户角色关联被复合外键拒绝。
- RLS 集成测试：非 Owner 运行时账号、无租户上下文零行、跨租户插入拒绝、跨租户角色关联被复合外键拒绝、20 并发租户池无串线。
- 备份、SHA-256、隔离数据库恢复、文件一致性演练通过。
- 已知环境限制：本机无 Docker/Podman，Compose 可观测性与 ClamAV 容器栈仅完成配置校验；ClamAV 协议通过假 clamd 测试，未进行真实病毒库扫描。七牛/COS 未提供真实凭证，仅完成适配器编译与接口契约实现。GitHub Actions 未在远端仓库实际运行，本地等价 E2E 全部通过。
