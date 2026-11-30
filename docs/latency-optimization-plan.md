# 接口响应时间优化方案

## 1. 基线与验收口径

代码证据取自已提交的 `9ff6ca6`，文件行号均以该提交为准。运行基线使用合入 X-1 后的提交。后端为 Go 1.27、Gin、GORM/pgx、PostgreSQL、Redis 和 Casbin，模块沿 DDD 四层组织，统一在 `server/internal/app/app.go:100–145,156–228` 装配。已提交的 `885c54d` 提供 UoW 和 outbox 基础设施。UoW 复用上下文中的事务，提交成功后在调用线程执行 `AfterCommit`，outbox 入队复用同一个事务，worker 异步投递。X-1 接线及安全版本行为以 [fix-plan.md 第 4 节 X-1](fix-plan.md#x-1-会话撤销可靠性) 为准。证据见 `server/internal/platform/uow/uow.go:25–41,55–59`、`server/internal/platform/outbox/outbox.go:17–23,54–69,129–176`。

**20 ms 指 Go HTTP 服务处理时间。** 在包住 Gin 的 `http.Handler` 入口开始计时，在 Gin 返回后结束。计入 Gin 路由匹配、全部中间件及收尾、handler 读取请求体的等待、Redis/数据库往返和排队、JSON 编码、写响应时实际发生的阻塞和同步日志。另测 DTO/业务 handler 子阶段，以及写第一个响应字节的服务端耗时。连接建立、TLS、网关排队/压缩、Go HTTP 层进入 handler 之前的排队、handler 返回后剩余的传输和客户端处理，分别体现在其他指标。压测工具的端到端 RTT 单独报告。

**主目标**为常规接口的服务端 P99 ≤ 20 ms。常规范围覆盖用户、角色、API、岗位、字典、菜单、组织和文件元数据等有界查询及普通写操作，包含真实 RLS、普通账号和数据范围。发布建议门槛为 **至少 90% 的全部业务 method × route 达到 20 ms，并覆盖至少 95% 的正常业务请求量**。Day 0 导出 `router.Routes()` 并与 OpenAPI 对照，冻结路由、替代目标及流量权重。豁免路由仍计入覆盖率分母，单独列出实际达标数。健康、metrics、pprof、CORS 预检和未匹配路由单独统计。用路径参数、分页或过滤值分组诊断时，一个路由只计一次。若冻结后确认硬豁免数量使 90% 路由覆盖率在当前契约下无法达到，交付全部常规路由的达标情况、实际覆盖差额及可拆分路由清单，由负责人确认阶段门槛。

P50 表示常见成本，P95 用于识别排队与回归，P99 用于发布验收。按 method + 路由模板统计，每条主要路由每轮至少 10,000 个计入样本，报告三轮及最差一轮。生产按滚动 30 分钟诊断并观察发布后连续 7 天，低频路由按天或跨天累计，样本不足由固定场景补齐。范围内用成功请求、预期拒绝和全量分别观察，压测单独记录预期的 401/403，常规有权流量的 5xx、客户端超时及意外拒绝合计 ≤ 0.1%，所有意外失败计入验收失败分母。固定场景下用 `20 ms 内成功数 / 全部应成功尝试数 ≥ 99%` 校验，防止快速失败压低分位数。

### 1.1 豁免与替代目标

以下是第一轮容量和发布目标，需以 X-1 后预发布同配置实测校准。物理下限按单次请求的串行关键路径判断，比较给定硬件和负载下实际测得的必经阶段与整个路由 P99。各分段 P99 求和不能证明端到端下限。

| 接口或场景 | 20 ms 可行性与证据 | 替代目标（P99） |
|---|---|---|
| `POST /auth/login` 及创建用户、改密、密码重置等需计算密码哈希的操作 | Argon2id 配置为 64 MiB、3 轮、并行度 2。登录执行密码校验，未知账户走 dummy hash，改密需校验旧密码并生成新哈希。测出单次或两次哈希的串行耗时后即可判定硬件下限。登录还经过限流、资料查询及会话签发。证据见 `server/internal/platform/auth/password.go:15–20,28–63`、`server/internal/platform/auth/service.go:79–144,188–203`。 | 登录 ≤ 300 ms，单次哈希写 ≤ 350 ms，校验加重新哈希 ≤ 500 ms。各自记录哈希 P99、CPU/内存饱和点和有限并发队列。 |
| MFA setup/confirm/verify/recovery、账户 MFA 状态变更 | TOTP 的算术部分可进入 20 ms。完整流程还包括 QR 或恢复码生成、挑战读写、防重放、因子持久化或会话签发/撤销。按各分支计时。证据见 `server/internal/platform/auth/mfa/service.go:184–293,296–355`。 | 挑战信息查询 ≤ 20 ms，setup/TOTP verify ≤ 100 ms，confirm/recovery 等变更 ≤ 200 ms。人工输入时间在客户端单列。 |
| `POST /auth/refresh`、切换租户 | 刷新等待数据库行锁、轮换事务和 X-1 提交后 Lua，锁冲突取决于并发。切换租户另有身份验证和新会话签发。证据见 `server/internal/platform/auth/session/service.go:142–233`、`server/internal/platform/auth/platform/platform.go:38–77`。 | 无同会话冲突 P99 ≤ 50 ms，轮换竞争场景单测 P99 ≤ 100 ms 并验证重放拒绝。实测稳定 ≤ 20 ms 后可归回常规。 |
| OIDC callback | token exchange 和身份提供方响应是串行外部依赖，无法承诺 20 ms。provider 列举及纯本地分支按常规口径。证据见 `server/internal/app/app.go:185–187`、`server/internal/platform/auth/oidc/oidc.go:184–213`。 | 本服务可控阶段 ≤ 100 ms，正常 IdP 下整条服务端 ≤ 1 s，分别跟踪超时及外部 RTT。 |
| `POST /files`、单文件重扫、ClamAV | 读 multipart、哈希、写本地或对象存储、内联扫描均随字节数及依赖负载增长。20 MiB 在 1 Gbit/s 链路仅传输就约需 168 ms，ClamAV 还要读取数据与执行扫描。本地 `engine: noop` 只能测控制流程。证据见 `server/internal/modules/basic/file/handler.go:89–128`、`service.go:47–104`、`scan.go:17–43,98–132`、`configs/server.local.yaml:53–56,72–80`。 | 异步模式下，收完请求体以后的持久化与返回 `pending_scan`，1 MiB ≤ 250 ms、20 MiB ≤ 2 s。ClamAV 执行 1 MiB ≤ 2 s、20 MiB ≤ 10 s。扫描排队单列，现有每 2 分钟调度下先以入队至开始 ≤ 150 s 验收正常负载，待测吞吐后再缩短调度周期。内联留存时分别报告传输、存储与扫描总时长。未批准文件维持禁止下载。 |
| 文件下载、未来大批量导出 | 下载当前含 `io.Copy`，外部存储、流速和背压决定总时间。已提交路由未见独立导出入口，导出是未来契约。X-2 的一次性不透明票据可单独计时。证据见 `server/internal/modules/basic/file/handler.go:191–224`、`routes.go:5–12`、`docs/fix-plan.md:358–362`。 | 下载授权/票据签发 ≤ 20 ms，服务端首字节本地 ≤ 100 ms、远程存储 ≤ 300 ms，完成时间按大小与吞吐分档。未来导出持久化受理 ≤ 50 ms，10 万行队列等待加生成 ≤ 60 s，超大批次另定容量。 |
| 大范围精确统计、全量树、批量安全写 | 深分页、低选择性模糊匹配、全租户精确计数、大树编码、批量撤销和锁等待随数据规模增长。路由仍纳入覆盖率。只对冻结的重型输入另设预算，普通输入保留 20 ms。证据见 `server/internal/modules/basic/audit/gorm_repository.go:29–55,79–103,131–157`、`server/internal/modules/system/menu/model.go:28–43`、`docs/fix-plan.md:165–195`。 | 有界审计时间窗口的列表沿用 20 ms，跨大窗口精确统计 ≤ 150 ms（初始样本 100 万行），异步统计受理 ≤ 50 ms。大型租户全量树（约 1 万节点）≤ 100 ms，有界子树 ≤ 20 ms。批量安全写以 1,000 个受影响会话/用户为初始分档，提交及响应 ≤ 150 ms，撤销生效/策略传播另按 X-1 验收。 |

## 2. 打点与复现

### 2.1 指标和采样

本地 API 监听 `:8080`，控制 DSN 与 `keel_runtime` DSN 都指向 `127.0.0.1:5439`，Redis 为 `127.0.0.1:6379`、DB 0。控制池配置 20 open / 10 idle / 1h。metrics 默认 `127.0.0.1:19090/metrics`，pprof 默认 `127.0.0.1:6060`，OTel exporter 默认关闭。代码当前由 `RequestLogger` 记录 HTTP histogram，计时从进入该中间件到内部 `c.Next()` 返回，覆盖 audit 入队，漏掉外层 RequestID、Trace、Recovery、CORS 及自身的同步 stdout。现有 `Metrics.Middleware()` 可复用设计，但当前未装配。证据见 `configs/server.local.yaml:1–19,82–90`、`server/internal/app/app.go:161–166,237–275`、`server/internal/platform/middleware/middleware.go:70–101`、`server/internal/platform/observability/observability.go:39–56,68–70,90–100,114–168`。

| 测量层 | 补充内容与验证 |
|---|---|
| HTTP/Gin | 新增 `http_server_handler_duration_seconds{method,route,outcome}`，由外层 HTTP wrapper 以 `defer` 记录，Gin 内传递路由模板和最终结果，请求共用一个路由记录槽。匹配失败用 `unmatched`，正常完成、预期拒绝及失败使用有限 outcome。保留原序列对照，避免同指标双计数。验证普通、预检、404、鉴权拒绝、panic 和取消均只观测一次。若包装响应 Writer，保留底层流式能力，避免观测改变文件响应行为。 |
| DB 连接与执行 | 给 UoW、租户池冷建连和路由锁、SQL 驱动调用、行读取/Scan、BEGIN/COMMIT、AfterCommit 各自打点。导出控制池及租户池汇总的 `DB.Stats()`，包括 WaitCount/WaitDuration、InUse/Idle/Open、回收原因。仅池累计增量用于观察排队趋势，`ΔWaitDuration/ΔWaitCount` 只表示发生等待者的均值。请求级等待可先在诊断版本对可控读路径测 `sql.DB.Conn(ctx)`，对事务测外层 `BeginTx` 与驱动 Begin 的差值并标注剩余开销。记录取连接与重连开销，驱动耗时仍含网络。用 PG 执行/锁指标和 EXPLAIN 进一步归因。勿将 `gorm` 回调墙钟直接标为数据库执行时间。 |
| SQL 统计 | 用有限 query family 区分 scope、count、page、关系装饰和写入。记录请求内 SQL 数和返回行数。用 `pg_stat_statements` 的快照差和 `pg_stat_activity` 等待事件确认累计执行、读取和锁争用。对实际绑定值及 `keel_runtime` 跑 `EXPLAIN (ANALYZE, BUFFERS, SETTINGS)`，配置同样的 `app.tenant_id`，核对实际行数、排序、Heap Fetches 及耗时。EXPLAIN ANALYZE 的写查询只在可丢弃的数据库中测试。 |
| Redis/RequireAuth | go-redis hook 区分 `access.lookup`、`sv.check`、`sv.db_fallback`、`session.issue`，分别记录批次数、命令数、整体耗时、命中、重试与超时。收集 PoolStats 并区分池等待、连接建立和服务端执行线索。单独测单键缺失、双键缺失、Redis 超时和登出撤销，核对错误映射。 |
| Casbin / 数据范围 | 记录缓存命中/未命中、超级账号分支、Enforce 耗时、reload 构建及传播延迟。数据范围按 `all/self/org/org_children/custom` 的有限场景分类，重叠时用预定义优先规则或 `mixed`。单独比较 resolver SQL 数与结果规模。 |
| JSON / 日志 / worker | 在响应渲染层测 marshal CPU 与写流墙钟，另采样 payload 字节数。测 stdout 写入和 audit 入队，记录队列深度、丢弃、持久化时长、批次和错误。记录 outbox 队列年龄、尝试、失败及安全事件实际生效时间。 |

HTTP 直方图使用秒，建议桶 `0.001, 0.002, 0.003, 0.005, 0.008, 0.010, 0.012, 0.015, 0.018, 0.020, 0.025, 0.030, 0.050, 0.075, 0.100, 0.150, 0.200, 0.300, 0.500, 1, 2, 10, 30, 60`。原直方图默认桶缺少 20 ms 边界。分层直方图用适合自身量级的桶，实例间先按桶聚合再计算分位。指标标签只用模板及有限枚举，隔离不同实验环境，避免使用租户 ID、用户 ID、原始 URL、token 或 SQL 参数。OTel 保持异步批量导出，诊断抽样从 1–5% 开始，主验收用全量 histogram。以慢 trace 还原串行关键路径，嵌套 span 使用独占时间以免重复归因。现有 trace 的原始 `url.path` 应收敛为模板，避免记录凭据和敏感字段。使用同一负载比较启用打点前后的开销。 [Prometheus 直方图实践](https://prometheus.io/docs/practices/histograms/)

```promql
histogram_quantile(0.99,
  sum by (method, route, le) (
    rate(http_server_handler_duration_seconds_bucket{job="keel-server",outcome="success"}[30m])
  )
)
```

将 `0.99` 改为 `0.50` 或 `0.95` 得到相应分位。精确阈值判定用 `le="0.02"` 桶增量。压测将服务端指标与客户端应成功的请求总数对账，独立补计网关拒绝或连接错误等未进入 handler 的请求。线上按对应路由统计失败率及低频分位置信度。

### 2.2 本地和预发布压测

1. 使用独立测试 PG 数据库与 Redis 实例或逻辑库。配置本地路径和环境覆盖项，确认两个 PG DSN 均指向该测试库、运行身份是 `keel_runtime`、迁移已推进到 X-1 对应版本。记录 Go/PG/Redis 版本、实例 CPU/内存、PG RTT 和 Redis RTT。启动可用 `cd server && go run ./cmd/api -config ../configs/server.local.yaml`，有本地日常实例时改用独立配置和端口。测量编译完成后的服务。生产等价对照应启用 Gin release 和实际的日志管道。当前 `APP_ENV` 同时影响生产校验及 Logger，先读 `server/internal/config/config.go:167–199` 和对应校验，保持相同安全配置，分别标记本地默认与生产等价的跑次。
2. 构造可重复的数据快照。小档 2 个租户，每租户至少 1 万用户、100 角色、500 菜单、500 组织和 10 万审计行。大档至少 20 个租户，其中热点租户 10 万用户、1,000 角色、1 万组织节点、100 万审计行，含冷租户和跨租户同名项。分配普通账号多个角色，构造宽树/深树、稀疏/密集角色成员、软删除历史、冷热文件元数据。执行实际 ANALYZE，记录可见行数及索引大小。预发布优先采用脱敏后的规模和分布。
3. 覆盖 `page_size=20/100`、首页和深页，关键词的宽匹配、窄匹配及无结果，带/不带组织筛选，`all/self/org/org_children/custom`，普通用户与 super，单租户热读和多租户混合。通过真实登录预领一组有效 token，正式窗口内维持有效，轮换账号和资源；另设登录/刷新专场，遵守限流且每个并发流用独立 refresh cookie，额外单测同会话竞争。业务写用测试资源和有效 DTO，隔离重复写、缓存以及冲突，批量安全写用独立测试账户。
4. 先以 50/100/200 req/s 阶梯寻找拐点，目标负载以生产业务高峰及其流量结构为准。未取得生产数据前用每实例 100 req/s 做规划基准，另跑 1.5 倍峰值容量测试。稳态预热至少 60 s，正式每轮至少 5 分钟且每路由样本达标。混合流量起步用 70% 列表、15% 详情、10% 树、5% 写，再以线上分布替换。每组跑三轮，记录实际施加速率、饱和点和压测机 CPU。分别跑热态、冷租户首请求、Redis 版本缓存过期/丢失、权限 reload、审计/outbox 积压情况下的对照。保留压测后二进制结果、指标截图、慢 trace 和 EXPLAIN。配置、数据库快照和负载完全相同时比较 before/after。

以下命令使用测试账号凭据和本地服务。用有真实角色与数据范围的 `BENCH_TOKEN`。输出文件默认在系统临时目录。每轮在快照重置后启动，换路由即可做单场对照。 [Vegeta 文档](https://github.com/tsenart/vegeta) · [wrk 文档](https://github.com/wg/wrk)

```bash
# 按测试配置设置 BENCH_TOKEN 和已知存在的 BENCH_USER_ID。
set -o pipefail
: "${BENCH_TOKEN:?set a valid test access token}"
: "${BENCH_USER_ID:?set an accessible user id}"
bench_url=${BENCH_URL:-http://127.0.0.1:8080}
bench_results=$(mktemp -d "${TMPDIR:-/tmp}/keel-latency.XXXXXX")

vegeta_target() {
  printf 'GET %s%s\nAuthorization: Bearer %s\n\n' "$bench_url" "$1" "$BENCH_TOKEN"
}
vegeta_target '/api/v1/users?page=1&page_size=20' |
  vegeta attack -rate=100/s -duration=60s -timeout=2s > /dev/null
vegeta_target '/api/v1/users?page=1&page_size=20' |
  vegeta attack -rate=100/s -duration=5m -timeout=2s > "$bench_results/users.bin"
vegeta report "$bench_results/users.bin"

# 固定并发用来定位饱和点，发布判定使用固定到达率。
wrk -t2 -c32 -d60s --latency --timeout 2s \
  -H "Authorization: Bearer $BENCH_TOKEN" \
  "$bench_url/api/v1/users/$BENCH_USER_ID"
curl -fsS http://127.0.0.1:19090/metrics
go tool pprof -top 'http://127.0.0.1:6060/debug/pprof/profile?seconds=30'
```

CPU profile 在另一次同负载复现中抓取，避免影响正式计时。混合负载用 Vegeta targets 重复条目表达权重，写条目使用相应 HTTP method、`Content-Type: application/json` 和 `@文件路径`，分配独立目标资源。通过完成请求数和服务端 count 检查实际是否维持设定到达率。客户端瓶颈或目标数据耗尽的跑次重测。在线上等价环境另外检查高峰时 Go/Redis/PG 的跨主机 RTT。

### 2.3 Before / After 记录模板

| 提交 / 环境 / 轮次 | 路由与场景 | 数据档 / 权限 / 热冷 | 目标 / 实际 RPS / n | 服务端 P50 / P95 / P99 (ms) | ≤20 ms 且成功 / 应成功 | RTT P99 (ms) | 超时 / 意外错误 | SQL 数 / DB 等待 / SQL 墙钟 | Redis 批次 / 回源率 | Casbin 命中 / JSON / 日志 | 证据 |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Before / X-1 后 / 1–3 | GET /users | 大档 / org_children / 热 | 待测 | 待测 | 待测 | 待测 | 待测 | 待测 | 待测 | 待测 | traces、metrics、EXPLAIN |
| After / 同口径 / 1–3 | GET /users | 大档 / org_children / 热 | 待测 | 待测 | 待测 | 待测 | 待测 | 待测 | 待测 | 待测 | traces、metrics、EXPLAIN |

另记录版本缓存/策略生效时长、审计丢弃、outbox 失败、PG 各池峰值、锁等待、CPU/GC、响应字节和豁免路由按大小分档。表内数据由实验填充。

## 3. 分层延迟预算

单位为 ms。分配给同一请求关键路径的阶段，用于找瓶颈。常规列表为受控页面 ≤ 100 行，树预算初始覆盖 1,000 节点以内，写为有限行数的事务。SQL 栏包含客户端驱动、查询执行和结果读取以及适用的事务命令，独立列池等待/建连和数据范围。两次 Redis 往返按近距离部署预算。只有端到端直方图用于最终 P99 判定。

| 阶段 | 简单 CRUD 列表 | 树形列表 | 详情 | 普通写 | 密码登录 |
|---|---:|---:|---:|---:|---:|
| Gin 链本身，路由、RequestID、CORS、Trace、Recovery | 0.5 | 0.5 | 0.5 | 0.5 | 1 |
| RequireAuth，access 与安全版本 Redis 检查 | 2 | 2 | 2 | 2 | 0 |
| Casbin，含判定缓存 | 0.5 | 0.5 | 0.5 | 0.5 | 0 |
| RLS 每请求 SET LOCAL，当前租户池方案 | 0 | 0 | 0 | 0 | 0 |
| SQL 池等待及建连分摊 | 2 | 2 | 2 | 2 | 6 |
| 数据范围解析，含该阶段 SQL 和应用计算 | 3 | 3 | 2 | 2 | 0 |
| 业务 SQL，含必要 BEGIN/COMMIT、outbox 写及应计登录审计 INSERT | 6 | 4 | 6 | 7 | 36 |
| DTO 校验/映射、组树、JSON 及小响应写 | 2 | 4 | 1.5 | 1 | 4 |
| 请求日志和 audit 入队 | 1 | 1 | 1 | 1 | 2 |
| 安全或业务附加处理，含登录限流、会话 Redis 与同步提交后 hook | 0 | 0 | 0 | 1 | 20 |
| Argon2id | 0 | 0 | 0 | 0 | 200 |
| 剩余余量 | 3 | 3 | 4.5 | 3 | 30 |
| **合计** | **20** | **20** | **20** | **20** | **299** |

当前租户设置随建连完成，冷启动开销记入池成本。若架构阶段引入共享池事务方案，为 `set_config` 预留一次 DB RTT（先验 0.5–2 ms），并单列读路径新增的 BEGIN/COMMIT、占用连接和锁，该成本从相应总预算切出后重验。安全版本回源单列，纳入常规路由总体。版本过期同时回源时若读穿比例接近 1%，必须测冷路径能否同样进入 20 ms。

## 4. 优化清单

表中的收益是用于排序和设计实验的估计。实际收益填写到第 2.3 节，以单项 A/B 和组合下的同负载结果为准。

### 4.1 HTTP、鉴权与授权

| 决策 | 现状证据与问题 | 改法 | 预计收益 | 风险与验证 |
|---|---|---|---|---|
| **采纳** 请求日志瘦身、现有短路优先 | `server/internal/app/app.go:54–63,161–166` 使用同步 JSON stdout。 `server/internal/platform/middleware/middleware.go:45–65,70–101` 的 CORS 已短路预检，`record` 装配为 nil。每请求同步 INFO 可受日志采集背压影响。 `server/internal/platform/auth/handler.go:527–551` 已在 Bearer 缺失及鉴权失败时短路。 | 先测 stdout 独占时间。核对运维需求后对常规成功访问日志做早期采样与 `logger.Enabled` 检查，生成 attrs 前短路。保留 5xx、异常慢请求及安全审计，复用规范化路由、principal 和 ClientIP 读取。无 tracing 配置的路径可跳过 trace 构建，保留启用时传播。 | 去掉被采样请求的一次同步 stdout，日志背压时预估 P99 改善 1–5 ms，需 A/B。 | 检查日志关联、错误覆盖、CORS 和路由权限。人为放慢日志采集，确认请求 P99 和日志丢失量符合约定。 |
| **采纳** 审计队列测量与条件批写 | `server/internal/modules/basic/audit/middleware.go:15–39` 入队。 `server/internal/modules/basic/audit/service.go:28–37,52–95` 使用两个有界队列、后台逐条持久化，满时同步 Warn，落库本身不阻塞请求，但会与业务争 PG；登录审计在 `server/internal/platform/auth/session/service.go:500–510` 同步写。 | 加深度、丢弃、写失败和 flush 计数。满队列告警限频。确认竞争后按类型有界批写，起测 32–64 行或 20–50 ms flush，验证关闭 drain；后台写配置单独预算。登录/安全审计继续计入关键路径，若需迁移到持久化机制，先确认审计契约。 | 从每条 INSERT 降为每批一轮 DB 操作（以实际批次为准），缓解后台 WAL 和池竞争。 | 预发布模拟队列满、PG 暂停和 shutdown，验证无新增丢失、顺序/审计查询语义及告警；重要操作审计的持久化要求由负责人确认。 |
| **不采纳** 重写 gRPC-style context 透传 | `server/internal/platform/middleware/middleware.go:20–29`、`server/internal/platform/observability/observability.go:149–165`、`server/internal/platform/auth/handler.go:544–551` 使用 Go `context.Context`；OTLP gRPC 是 trace 导出链路。 `server/internal/platform/uow/uow.go:25–34` 的事务也依赖上下文。 | 保留 context 的取消、trace、principal、租户和事务传递。仅在 pprof 指出显著重复复制时局部减少分配。 | 预计微秒级，优先级低。 | 路径基准需对比取消传播、trace/Lua/DB 是否继承 deadline 和分配数。 |
| **采纳** X-1 Redis 命令合并 | `server/internal/platform/auth/session/service.go:320–338` 的已提交热路只有 access lookup。X-1 按 `docs/fix-plan.md:347–354` 在解码后检查用户/租户版本，典型 3 个 GET，适用单版本路径 2 个，冷路径另有 DB 回源。第一个 GET 的 claims 提供两个版本键所需 ID。 | 阶段一 GET access，检验格式与过期。阶段二对已知版本键用一次 pipeline 批量 GET，单节点也可对照 `MGET`。两键并发回源或合并 DB 查询只有在 RLS 与缺失语义等价时采用。按键区别缺失和故障，保留权威版本比较、刷新查主库、原子签发、批量撤销及 outbox 重试。Redis 超时按 X-1 错误语义拒绝授权，版本读取或回填防止旧值覆盖更新值。 | 双版本热态 3 个串行 RTT 变 2 个，节省约一个 Redis RTT（本地量级预估 0.1–0.5 ms，近区预发布 0.3–2 ms，以实测为准）。 | pipeline 只减少往返。验证命令数、批次数、缓存缺失、并发顺序、Redis 断线、旧 token 401、新 token 授权变化及 X-1 一致性。Redis Cluster 若后续采用，只有同槽键才可直接用多键命令，跨槽 pipeline 也需按节点测。 [Redis pipeline 文档](https://redis.io/docs/latest/develop/using-commands/pipelining/) |
| **本期不采纳** `sv:user` / `sv:tenant` 100 ms–1 s 进程内微缓存 | 基线证据为 `docs/fix-plan.md:350–353` 的 60 s Redis 缓存及提交后即时刷新；`server/internal/platform/outbox/outbox.go:54–69,129–176` 提供持久化重试。L1 会让 Redis 已刷新的版本无法即时用于其他实例，叠加版本过期、延迟回填和通知丢失风险。 | 默认每次核对版本。只有 pipeline 后仍超出预算、且负责人批准额外撤销窗口时考虑 100 ms 起步的有界 L1，绝对 TTL、上限 1 s，禁用滑动续期和错误复用。提交后先更新权威 Redis，再广播租户/用户版本，实例单调失效，outbox 补偿，订阅断线清空并旁路至 Redis，禁止旧值重新填回。L1 截止时间不得晚于源版本缓存截止时间。任何要求 Redis 刷新即全实例拒绝的路径继续逐请求读取。 | 双键同时命中理论省第二批 RTT，收益上限约一个 Redis RTT。 | 多实例模拟消息丢失/乱序、断线、主从切换、并发撤销与命中，证明生效时间仍符合获批上限。Redis 刷新成功与失败分别验收，且 60 s 的 X-1 兜底窗口不因 L1 延展。 |
| **采纳** Casbin 现有缓存加固，按剖析优化 miss | `server/internal/platform/authz/service.go:26–40,80–109,113–151,154–189,192–232`。现有内存 enforcer、5 万项上限的 user/method/route 判定缓存，reload 时重建，超级用户短路。策略构建只见用户到角色分组关系，未见应用层角色到角色继承。缓存满后 miss 穿透；分离更新 enforcer、generation、cache 存在并发交叉窗口。 | 同一快照发布 enforcer 和该代缓存，旧请求只回填自身快照。保留路由模板、方法与用户/有效租户上下文相符的缓存键，与 X-1/X-5 传播机制对齐；多实例报告已应用版本。优先测 miss、keyMatch2 和角色边查找。缓存容量或角色匹配索引只在 miss 超预算时调整，保留通配和直接/继承语义，以现有 Enforce 作等价参照。 | 热命中预计保持亚毫秒，目标 Casbin 全阶段 P99 ≤ 0.5 ms。避免多次清空/填满时产生长尾。 | 复用 `server/internal/platform/authz/benchmark_test.go:32–58`，加入热点/多账号、冷 miss、拒绝、通配、策略重载并发对照，race 与跨租户验证。容量调整对比 RSS 和 GC，合并前确认无旧策略覆盖新版本。 |

### 4.2 RLS、连接与 GORM

| 决策 | 现状证据与问题 | 改法 | 预计收益 | 风险与验证 |
|---|---|---|---|---|
| **采纳** 保留连接亲和性，给租户池设总预算和冷建连限制 | `server/internal/platform/database/tenant.go:33–48,55–87,109–124,154–204` 按租户缓存独立池，PG 建连 options 决定 `app.tenant_id`，租户池每池最多 10 open / 2 idle，生命周期 1h 独立写死。首次建池持全局 mutex。 `server/migrations/000006_tenant_rls.up.sql:15–18` 强制 RLS。 | 先比较池等待与数据库并发。控制池和租户池分开设置并统一纳入预算，热点租户按需预热。多租户出现冷建连阻塞时，按租户合并建池请求，避免持全局锁进行握手。建立池数和租户总连接预算，空闲池逐出需尊重已借出的连接和在途事务。 | 热路径保持 0 次租户设置 RTT，冷租户并发时从“等待其他租户建池”降到本租户冷建池成本。 | 用许多冷租户并发初始化叠加热流量，观察 pool mutex、PG 连接峰值、取消和关闭行为。验证显式 control 路径与租户路径隔离。 |
| **可选** 连接规模逼近上限时评估共享 runtime 池 | 同上；`server/internal/platform/uow/uow.go:25–41` 把 tx 放进 context，`server/internal/platform/database/tenant.go:198–204` 选择源池再开启事务。普通 `SET` 在连接复用时可能遗留租户，连续两次 `sql.DB` 调用也未必借到同一连接。 | 共享池 PoC 使用 runtime role，在显式事务内先参数化执行 `SELECT set_config('app.tenant_id', $1, true)`，再用同一 tx 处理该边界内的业务 SQL。已有 UoW 复用该 tx；无 DB handler 无须开启事务，JSON 与外部 I/O 留在事务之外。普通会话级 `SET`、池级单独执行 `SET LOCAL`、未绑定同一 tx 的读写均不采纳。保留 control 独立身份及 RLS。 | 连接上限由“活跃租户 × 每池上限”收敛到每实例共享池上限；SET 多 1 RTT，原本无事务的读还增加 BEGIN/COMMIT。 | 两租户交错并发、连接池大小为 1 的强制复用、回滚/取消/超时、事务嵌套和 outbox 写测零串租及无遗漏。用 pgx/GORM 实际驱动验证。同一 N+1/SQL 负载下比较 P99、活跃连接与锁等待。 [PostgreSQL SET 文档](https://www.postgresql.org/docs/18/sql-set.html) |
| **采纳** Logger 与连接池调优 | `server/internal/platform/database/database.go:19–42`、`server/internal/platform/database/tenant.go:71–85,224–230` 在 local 使用 Info、production 使用 Warn，有底层控制和租户池以及外层 GORM。 `configs/server.local.yaml:9–14` 的配置只直接覆盖控制池，租户池另限额。 | Day 0 先跑现有 local 和等价 release 对照。首周让压测/预发布可独立选择 Warn，保留错误及慢 SQL 诊断并参数脱敏。根据实际 PG 容量分摊每实例连接数，配置 idle 保持常用热连接，测 30–60 分钟 lifetime 并按代理/NAT/DB timeout 选值，避免所有实例同一时刻回收。PG CPU/IO 先饱和时应减小并发和 SQL 成本。 | 避免正常 SQL 逐条格式化与输出。日志或池等待主导时，预估可省 1–5 ms；无等待时扩大池无收益。 | A/B 记录 DB WaitDuration、等待者数、SQL 读写与错误。覆盖实例滚动部署时连接峰值。 |
| **可选** PrepareStmt 与协议 A/B | `server/internal/platform/database/database.go:19–26`、`server/internal/platform/database/tenant.go:71–75,228–230` 未启用 GORM `PrepareStmt`，使用 pgx，默认 extended 配语句缓存。外层 GORM 的 `Conn: pool` 会按 context 路由实际池。 | 以默认 extended 为首选，分别 A/B pgx 默认语句缓存、extended 无缓存模式、simple protocol。以实际控制/租户 DSN 所创建的库为修改点。只有重复 SQL 较多且收益稳定时，验证在正确的底层池隔离 GORM PrepareStmt，禁止对跨租户路由包装器开启共享 SQL 文本级 stmt 缓存。受同一代理模式、参数类型、动态 IN 基数影响，需要独立验收。 | 已有 pgx 缓存，GORM 二级缓存可能接近零收益；只有总体 P99 改善 ≥ 5% 或 CPU 明显降低才考虑。 | 校验跨租户、迁移后计划失效、prepared statement 占用、冷热建连、不同参数倾斜下的 generic/custom plan 和查询结果。 [GORM PostgreSQL 连接配置](https://gorm.io/docs/connecting_to_the_database.html#PostgreSQL) |

连接预算按数据库实例计算。先从 `max_connections` 扣除 PG 保留槽、其他应用、迁移/运维和滚动发布余量，再按同时在线 API 副本数分摊。上界估算为 `同时在线副本数 × (控制池 MaxOpen + 单实例所有驻留租户池 MaxOpen 之和 + 独立 worker/监控池 MaxOpen)`，共用池的 worker 只计一次。例：100 槽留足 25 槽后，3 个同时在线副本每副本仅有 25 槽可用，本地默认 20 + 10 已超出分摊。可先试控制 6、租户合计 16、独立进程内工作池 3，实测核定。 `max_idle_conns ≤ max_open_conns`，idle 计入总连接，切换配置同时核对 `ConnMaxLifetime`、闲置回收与冷启动。优先保持 `keel_runtime` 访问，无租户上下文的受保护请求应在进入租户查询前被挡住。

### 4.3 SQL、读模型与索引

| 决策 | 现状证据与问题 | 改法 | 预计收益 | 风险与验证 |
|---|---|---|---|---|
| **采纳** 角色成员 N+1 批量聚合 | `server/internal/modules/system/role/gorm_repository.go:34–61` 为 count + page + 每角色一条成员 count。 `server/migrations/000001_core.up.sql:110–115` 的连接表主键以 tenant、user 起头。 | 先分页角色，再对当前页 ID 执行 `SELECT role_id,count(*) ... WHERE tenant_id=? AND role_id IN (...) GROUP BY role_id`。缺失角色计数补 0，评估第 4.4 节倒排索引。 | 查询数从 2+N 降到 ≤3，20 行页通常省 19 次往返。 | 对照成员数和排序，测试空页、软删、跨租户成员和查询失败的处理，跟踪 20/100 行页开销是否仍随行数增加。 |
| **采纳** 数据范围往返与用户装饰优化 | `server/internal/platform/datascope/scope.go:38–125` 普通账号可触发最多 4 条查询，`all` 判断前也读用户组织。 `server/internal/modules/system/user/handler.go:49–65,232–255` 和 `gorm_repository.go:42–68,215–242` 的用户页已有批量装饰，仍有最多 3 次装饰查询且当前行读含密码哈希。 | 提前根据已有角色结果短路 `all`，按 scope 实际需要查组织。先测是否以等价 tenant join 合并角色和用户组织读取，避免未使用角色的额外访问。用户只投影列表所需字段。再对照“现有批量关系查询”与“页内 JOIN / 分别预聚合角色与岗位后 join”，避免多对多 join 的笛卡尔膨胀。 | `all` 可省 1 RTT，其他普通范围目标省 1–2 RTT，减少行字节和映射分配。 | 比对各种 scope 并集结果、部门缺失、已停用角色、叶子和越权查询。核对密码哈希不进入列表查询结果及日志，装饰结构和顺序与原契约一致。 |
| **采纳** 保持默认精确总数并优化热点查询；**可选** 延迟/估算与游标契约 | `server/internal/modules/system/user/gorm_repository.go:42–69`、`server/internal/modules/system/role/gorm_repository.go:34–49`、`server/internal/modules/basic/audit/gorm_repository.go:29–55,79–103,131–157` 均同步 count 和取页，有的带 DISTINCT 或模糊匹配。大范围 exact count 遍历成本独立于返回页大小。 | 先缩小投影、优化过滤和索引，count 保持同一租户、软删除及 scope 谓词；在已证实 join 基数等价的场景考虑 `EXISTS` 避免 DISTINCT 去重。经接口契约批准，再提供 `total_mode=none` / `has_more`（多读 1 行）、稳定 seek cursor 或独立精确统计。估算仅在租户/权限安全的聚合来源可用且明确标为估算时试用，全表 `reltuples` 或普通 EXPLAIN 全局统计不直接给租户。 `COUNT(*) OVER()` 只有执行计划优于两条 SQL 时才选。 | 有索引/过滤时计数目标压至 2–4 ms；选择性广的精确 count 可由替代契约节省整条扫描。 | 对比总数与结果集合、空页、同值排序、并发写入快照、深页和 RLS。逐路由记录估算误差和陈旧度，保持原消费方默认行为。 |
| **采纳** 全树在 Go 组装；**可选** 用递归 CTE 限定子树 | `server/internal/modules/system/menu/model.go:28–43` 每层递归扫描全表，最坏 O(n²)。菜单 API 关系已按批取（`server/internal/modules/system/menu/gorm_repository.go:22–37,69–82`）。组织树已有 parent bucket，并将无可见父节点的组织升为根（`server/internal/modules/system/org/service.go:29–36,142–174`）。对于 `org_children` 现状会先拉全租户组织再找后代。 | 菜单用 parent→children buckets 一次建图，沿 `sort,id` 保序组树，保持根和孤儿语义。完整组织树沿用既有实现。只为大租户的后代/限定子树做递归 CTE A/B，以 tenant + parent 索引扩展，校验环及权限边界，API 树继续在 Go 组装。 | 菜单最坏 O(n²) → O(n)，千级节点可能省数 ms；窄子树避免全租户组织行跨网络。 | 覆盖宽/深树、孤儿、环、筛选后的顺序、字节数和分配；CTE 对比小/大子树以及 RLS 下计划。 |

### 4.4 版本化索引草案

以 `server/migrations/000001_core.up.sql:46–47,82–85,107–115,137–138,184–199,224–226,262–263,279–295,312–345`、`000005_data_scope.up.sql:17`、`000009_tenant_integrity.up.sql:2–10` 和 `000010_security_outbox.up.sql:15` 为索引盘点基线，合并后补查 X-1 的新增迁移及预发布 `pg_indexes`。这些候选只在有真实查询计划和写入压测收益时进入迁移：

| 候选与决策 | 现有索引及缺口 | 预计收益、风险与验证 |
|---|---|---|
| **首周评估** `sys_user_roles(tenant_id, role_id, user_id)` | 现有 PK 为 `(tenant_id,user_id,role_id)`，反向角色成员计数和 X-1 角色撤销需按角色前缀访问。 | 覆盖成员键与 count，查询随实际角色成员数增长。看索引/位图读与 Heap Fetches，并测关系批写、WAL 和锁。 |
| **首周评估** 活跃用户 `(tenant_id,org_id,id DESC)` | 有 `(tenant_id,status,id)` 和 `(id,tenant_id)`，用户列表可过滤部门并按 id 倒序。 | 减少跨部门过滤和排序。full projection 仍可能回表，按部门和软删除比例验证收益；角色 scope 的 OR 分支独立看计划。 |
| **可选** 活跃启用字典 `(tenant_id,dict_type_id,sort,id) INCLUDE (label,value,color)` | 唯一键 `(tenant_id,dict_type_id,value)` 覆盖唯一性，排序 `sort,id` 另有成本（`server/internal/modules/basic/dictionary/gorm_repository.go:189–200`）。 | 对 `/dicts/:code` 冷加载的窄投影可能消除排序和大部分堆读取。先验证实际 DTO 字段。当前仓储读取时间戳、状态和审计字段，完整读取仍走堆。使用与部分索引谓词一致的固定启用条件检查 generic plan。额外 INCLUDE 会增大索引和 WAL。 |
| **架构阶段可选** 活跃组织 `(tenant_id,parent_id,id)` | 组织已有 tenant/status/id，菜单已有 tenant/parent/sort，组织递归 CTE 的父键访问待验证。 | 窄子树触发后再加，检查递归层的实际行数、循环次数和大树退化。 |

版本编号在 X-1 合入后从下一个空位分配，以下为 `<NNNNNN>_latency_<name>.up.sql` / `.down.sql` 内容草案，每对单独版本。索引 key 部分已覆盖对应的 count 或成员键访问。第三对是条件性 covering 索引。线上高写入量表采用并发构建，每个 migration 文件仅放一条 SQL，禁止事务包装。以项目固定版本 migrate 的 PostgreSQL driver 和启动/发布模式在预发布做 up → down → up，明确单一迁移执行者。索引构建失败后检查 dirty 状态及 `pg_index.indisvalid`，清理无效索引后按迁移记录恢复。 [PostgreSQL CREATE INDEX](https://www.postgresql.org/docs/18/sql-createindex.html)

```sql
-- up: latency_role_members
CREATE INDEX CONCURRENTLY idx_user_roles_tenant_role_user
    ON sys_user_roles (tenant_id, role_id, user_id);
```

```sql
-- down: latency_role_members
DROP INDEX CONCURRENTLY IF EXISTS idx_user_roles_tenant_role_user;
```

```sql
-- up: latency_org_user_page
CREATE INDEX CONCURRENTLY idx_users_tenant_org_page_live
    ON sys_users (tenant_id, org_id, id DESC)
    WHERE deleted_at IS NULL;
```

```sql
-- down: latency_org_user_page
DROP INDEX CONCURRENTLY IF EXISTS idx_users_tenant_org_page_live;
```

```sql
-- up: latency_enabled_dict_items
CREATE INDEX CONCURRENTLY idx_dict_items_enabled_order_cover
    ON sys_dict_items (tenant_id, dict_type_id, sort, id)
    INCLUDE (label, value, color)
    WHERE deleted_at IS NULL AND status = 'enabled';
```

```sql
-- down: latency_enabled_dict_items
DROP INDEX CONCURRENTLY IF EXISTS idx_dict_items_enabled_order_cover;
```

先复用现有文件和审计 tenant/created_at 索引，补稳定 id 次序索引前确认计划存在排序瓶颈。模糊 `ILIKE '%...%'` 由 B-tree 无法有效做前缀定位的宽匹配主导时，另评估 `pg_trgm`（依赖需批准）和存储/写成本。避免为多种低频组合都建索引。每项验收需有目标查询在 runtime role 下的 before/after 计划、实例 I/O 和写 P99。目标 SQL P99 至少降低 10% 或消除扫描热点，写 P99 的退化不得超过 5%，回滚用对应 down 版本。

### 4.5 JSON、压缩和低风险缓存

| 决策 | 现状证据与问题 | 改法 | 预计收益 | 风险与验证 |
|---|---|---|---|---|
| **采纳** 先减小装载和序列化工作；**可选** sonic/easyjson | `server/internal/shared/response/response.go:26–40` 使用 Gin `c.JSON`。标准构建走默认 `encoding/json`，先记录实际构建 tags。树、大列表编码与分配可能压过 DB。 | 保持 envelope/字段契约，先优化 DTO 投影与组树，明确页面/子树边界。CPU profile 显示 JSON ≥10% CPU，或有界路由编码 P99 ≥2 ms 且拖累总 P99 时，选热点 DTO 做 A/B。sonic 验证 Go 1.27、OS/arch 和构建兼容性。easyjson 评估生成维护和 CI 校验。 | 小响应收益预估亚毫秒；替换要求热点端点整体 P99 至少下降 1 ms 或 5%，且 CPU/GC 无回退。 | 对照空集合/nil、Unicode/HTML 转义、日期、数字、错误响应等 API 契约。基准报告 payload 字节、ns/op、allocs/op 和混合负载 P99。 |
| **本期不采纳** 应用内 gzip；**可选** 网关对较大 JSON 压缩 | `server/internal/app/app.go:161–174` 的 Gin 链未装 gzip，压缩策略需确认实际部署。压缩小 payload 的 CPU、排队和 gzip framing 可能超过流量收益。 | 若网关出口确有压力，从 gzip level 1 起步并 A/B level 3，动态 JSON 初始阈值 1 KiB，低于阈值、流式下载及已压缩文件关闭。确认 `Vary: Accept-Encoding`，避免双重压缩。登录、令牌/挑战或有敏感值与可控内容混合的响应维持不压缩。 | Go 服务端计时基本无直接收益。合适 payload 可节省出口，端到端收益随链路实测。 | 按载荷和 compressibility 比较出口、代理 CPU、首字节、RTT、流式与错误路径。若压缩让小响应 RTT P99 变差则上调阈值或撤回。 |
| **后续可选** 只读字典的版本化缓存 | `server/internal/modules/basic/dictionary/service.go:10,61–64,104–107,151–165` 已有租户维度 Redis 缓存，写后当前直接失效，outbox 已定义 `dict.invalidate`。 | 先验证现有命中率及失效失败。高频且允许陈旧的字典先用租户 + 字典标识 + 版本，提交后 outbox 通知使旧 key 自然过期。可合并同版本回源并限容量，不缓存授权结果或跨租户列表。 | 命中可省冷路径的字典类型与条目查询。 | 比对改名、删除、更新、Redis 断线及迟到请求回填。监测版本传播与陈旧读取上限。 |

## 5. 路线图、发布和回退

| 阶段 / 主责 | 执行顺序 | 验收门槛 |
|---|---|---|
| Day 0 / 后端 + SRE | 固定 X-1 后基线、路由清单、租户/角色数据和负载。先用现有指标及生产等价日志模式跑对照。随后提交外层 HTTP 指标与 SQL/池/Redis 分层最小打点，先完成诊断再选连接池调整。同步建立报表和慢 trace 采样。 | 每个代表路由三轮且每轮 ≥10,000，压测端与服务端观测对账。打点净 P99 开销 ≤0.5 ms 或 ≤5%（同时报告两项），单测辨识 20 ms 桶边界。快速项候选以各代表路由 P99 ≤30 ms 或较基线改善 ≥15% 为起步门槛。若无候选满足，基线仍交付并明确专门的耗时归因，首周优先处置。 |
| 第一周 / 后端 + DBA | 依次实施 X-1 Redis pipeline、角色列表批聚合、数据范围短路与用户投影、线性菜单树。根据瓶颈推进日志采样/审计批写和已验证索引，Casbin 快照和池改动分别验收。每次单项 A/B 后运行组合回归。 | 代表常规列表、树、详情、普通写均服务端 P99 ≤20 ms，热态 Redis ≤2 批、角色列表 ≤3 条业务 SQL（scope 另计），池等待/建连 P99 ≤2 ms。达到第 1 节的冻结覆盖率及错误门槛，豁免类达到替代目标，X-1/X-5、RLS、审计回归通过。 |
| 架构级 / 后端 + SRE + 产品 | 先优化仍超预算的路由。连接上限确认为瓶颈时做共享池事务 PoC。按数据分布协商分页/统计契约、字典缓存和大任务持久化受理。只有 PG 读负载被证实是容量瓶颈时评估只读副本，版本回源、refresh、撤销、写后读及权限数据走主库。异步失效与工作任务复用当前 PG/outbox/Redis 和 job 基础设施。 | 正常峰值和 7 天观测保持覆盖目标，1.5 倍峰值下常规 P99 ≤30 ms、错误率 ≤0.1%，无连接超用、长期 backlog、跨租户或陈旧授权。读副本按可观测 lag 路由，超过经批准的上限回主库。 |

先在两实例预发布验证，然后逐步放量 5% → 25% → 全量，每档观察至少 30 分钟且满足路由样本量，低流量补压。遇到常规路由 P99 持续超门槛、意外失败超 0.1%、撤销/策略生效超上限、审计新增丢失或跨租户异常时停止放量并回退对应配置或改动，保持 X-1 安全逻辑和版本数据。查询/索引分别回退，避免事故期间并发构建新的索引。物化视图只在大范围聚合热点稳定出现且能定义租户隔离、刷新和陈旧上限时考虑。独立搜索引擎仅作为 PG 搜索手段用尽后的长期可选，按成本和权限过滤正确性立项。

## 6. 本期边界与待确认事项

- 保持 C1 不透明双 Token + Redis、C2 Casbin 内存策略、C3 DTO 手写 `Validate()`、C4 版本化 SQL、C5 租户能力及 RLS。X-1 的数据库事务、批量撤销、提交后版本同步、Lua 签发、outbox 重试和刷新查库是验收先决条件。
- 本期不引入 JWT、签名票据或签名 URL，不降低密码哈希或 MFA 强度，不采用逐条删除 Redis token key 的撤销方案，不关闭 RLS，不把租户查询改走控制角色。Kafka、Elasticsearch 等组件仅作长期选项。前端感知优化不在本次范围。
- 产品与后端确认业务路由分母、峰值 RPS、常规及重型输入边界、替代 SLO，以及是否允许精确 count 延迟、游标分页、异步扫描/导出和受理应答契约。
- 安全与后端确认 Redis 更新成功时的撤销生效要求、失败时 X-1 的既定 60 s 上限、策略传播上限和各节点可用性规则。未确认微缓存额外一致性预算前默认关闭，读模型的陈旧度按字典等非安全数据单独审批。
- DBA 和 SRE 确认部署 PG 版本、实例内存、最大连接、日志预算、监控保留与产线迁移窗口。后端负责人确认 `pg_stat_statements`、`pg_trgm`、JSON 依赖以及审计成功采样的适用范围。三方共同确认关键操作审计可接受的丢失/延迟和任务重复投递语义。

## 附录 A · 数据库部署

先读取目标实例的 `SHOW server_version`、`max_connections`、`shared_buffers`、`effective_cache_size`、`effective_io_concurrency`、`work_mem` 和 WAL 配置。 `compose.yaml:2–3` 与本地端口 5439 的 PostgreSQL 可能是两套部署，按真实版本参数和存储能力调优。以下均为部署实验，按生产等价混合负载比对 P99、I/O 和热/冷差异。 [PostgreSQL 资源参数](https://www.postgresql.org/docs/current/runtime-config-resource.html)

| 参数 | 本地起点 | 生产试验和检查 |
|---|---|---|
| `shared_buffers` / `effective_cache_size` | 保持默认并记录实际值，避免压测抢占本机内存。 | 专用 PG 可从内存约 25% 试测 `shared_buffers`。`effective_cache_size` 是规划器估计，以实际可用的 PG/OS 缓存为参考，容器以 cgroup 配额为准。 |
| `effective_io_concurrency` | 记录默认值，按实际盘类型校准。 | 仅在监控指向读 I/O 时复测默认与 SSD 候选值，依 PG 版本、实际 I/O 路径和存储队列深度调整。对比 P99、读延迟及 IOPS。 |
| `work_mem` / autovacuum / WAL | 看排序写临时文件、死元组和 checkpoint。 | 优先对确定的重查询用受控 session/事务参数，基于节点数和并发估算内存。热表适配 autovacuum/ANALYZE，检查 visibility map、索引膨胀和 WAL/提交 P99。保持持久性。 |
| `pg_stat_statements` | 压测环境启用后记录开销和统计起始点。 | 按批准的部署方式配置 preload/extension。采集窗口差，保持 SQL 文本与参数脱敏。 |

## 附录 B · 网关与依赖部署

- 使用客户端到网关的 HTTP/2 多路复用，网关到 Go 单独配 upstream keepalive，并按应用 `IdleTimeout`（`server/internal/app/app.go:237–243`）协调网关空闲策略。比较新增连接、TLS 握手、网关 request time 和 upstream response time。
- 小 JSON 可以保持 `proxy_buffering`，便于隔离慢客户端，下载和流式响应按路由实测再关闭。上传关注 `proxy_request_buffering`，它会改变 Go handler 看到的读请求体时间，记录网关收包完成时刻以保持口径可比。代理到期与 Go 上下文取消同步验证。 [Nginx 代理缓冲文档](https://nginx.org/en/docs/http/ngx_http_proxy_module.html#proxy_buffering)
- API、PG、Redis 尽量就近部署，按实际 AZ/主机间串行 RTT 核算关键路径。禁止用网关缓存替代租户和用户鉴权；保留 `Cache-Control: no-store` 的 API 行为（`server/internal/app/app.go:170–174`）。
