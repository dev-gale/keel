---
title: 可观测性
description: 健康检查、Prometheus 指标全集、pprof 与 OTel 追踪，以及 20ms 目标下的延迟基线。
---

## 三根支柱的位置

Keel 把可观测数据分成三条独立通道，互不阻塞：

| 通道 | 端点 / 目标 | 监听 | 用途 |
| --- | --- | --- | --- |
| 健康检查 | `/health/live`、`/health/ready` | 业务端口 | K8s 探针、LB 摘除 |
| 指标 | `/metrics` | 独立端口（默认 `127.0.0.1:19090`） | Prometheus 抓取、告警 |
| 追踪 | OTLP gRPC | 外发到 collector | 单请求耗时拆解 |

pprof 是第四条，默认关闭，只在排障时临时开启。

## 健康检查

```go
// server/internal/app/health.go
func registerHealth(router *gin.Engine, db *sql.DB, redisClient *redis.Client) {
	router.GET("/health/live", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})
	router.GET("/health/ready", func(c *gin.Context) {
		status := readiness(c.Request.Context(), db, redisClient)
		code := http.StatusOK
		if status["status"] != "ok" {
			code = http.StatusServiceUnavailable
		}
		c.JSON(code, status)
	})
}
```

两个端点在**业务端口**上，无需鉴权，不经过 payload 加密，也不经过认证与授权。

就绪检查有 2 秒超时，并按依赖逐个短路：

```go
func readiness(ctx context.Context, db *sql.DB, redisClient *redis.Client) gin.H {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if db == nil || db.PingContext(ctx) != nil {
		return gin.H{"status": "unavailable", "postgres": false}
	}
	if redisClient.Ping(ctx).Err() != nil {
		return gin.H{"status": "unavailable", "postgres": true, "redis": false}
	}
	return gin.H{"status": "ok", "postgres": true, "redis": true}
}
```

响应体直接告诉你哪个依赖挂了：

```bash
$ curl -s http://127.0.0.1:8080/health/ready
{"postgres":true,"redis":true,"status":"ok"}

$ curl -s -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8080/health/ready
200
```

容器镜像用它做 healthcheck：

```dockerfile
HEALTHCHECK --interval=15s --timeout=3s --start-period=20s --retries=3 \
  CMD wget -q -O - http://127.0.0.1:8080/health/live || exit 1
```

注意用的是 `live` 而不是 `ready`。**不要**把 `ready` 用作 liveness 探针：
数据库抖动 30 秒会让 K8s 重启所有 Pod，而重启不会让数据库变快，
只会把问题放大成全站不可用。

## Prometheus 指标

### 指标全集

| 指标 | 类型 | 标签 | 含义 |
| --- | --- | --- | --- |
| `http_requests_total` | Counter | `method` `route` `status` | 请求计数 |
| `http_request_duration_seconds` | Histogram | `method` `route` | 默认桶（Prometheus DefBuckets） |
| `http_server_handler_duration_seconds` | Histogram | `method` `route` `outcome` | 自定义 24 桶，含 `le=0.02` |
| `auth_login_failures_total` | Counter | — | 登录失败 |
| `auth_refresh_replays_total` | Counter | — | 检测到的 Refresh 重放 |
| `authz_reloads_total` | CounterVec | `result` | 策略重载结果 |
| `authz_cache_total` | CounterVec | `result` | 决策缓存命中/未命中 |
| `authz_enforce_duration_seconds` | Histogram | — | Casbin `Enforce` 耗时 |
| `job_runs_total` | CounterVec | `result` | 定时任务执行结果 |
| `storage_failures_total` | Counter | — | 对象存储操作失败 |
| `file_scans_total` | CounterVec | `result` | 文件扫描结果 |
| `dependency_up` | GaugeVec | `component` | PostgreSQL / Redis 可达性 |
| `outbox_failed_total` | Counter | — | 超过重试上限的 outbox 事件 |
| `dict_cache_invalidation_failed_total` | Counter | — | 字典缓存失效失败 |
| `session_revoke_pending` | Gauge | — | 待清理的会话撤销事件数 |
| `redis_commands_total` | CounterVec | `operation` | Redis 命令数 |
| `redis_batch_duration_seconds` | HistogramVec | `operation` | Redis 命令批耗时 |
| `audit_queue_dropped_total` | Counter | — | 审计队列满被丢弃的行 |
| `audit_queue_writes_total` | CounterVec | `kind` `result` | 审计写库结果 |
| `audit_queue_depth` | GaugeFunc | — | 队列积压深度 |

### 两条延迟直方图

`http_request_duration_seconds` 用 Prometheus 默认桶（最细到 5ms），
适合看总量与 P95/P99。

`http_server_handler_duration_seconds` 用自定义桶，专门服务 20ms 目标：

```go
// observability.go
Name: "http_server_handler_duration_seconds", Help: "Time spent inside the complete HTTP handler.",
Buckets: []float64{.001, .002, .003, .005, .008, .010, .012, .015, .018, .020,
	.025, .030, .050, .075, .100, .150, .200, .300, .500, 1, 2, 10, 30, 60},
```

在 `.020` 处有一个精确边界，因此可以直接算出"20ms 内完成的比例"：

```promql
sum(rate(http_server_handler_duration_seconds_bucket{le="0.02"}[5m]))
/
sum(rate(http_server_handler_duration_seconds_count[5m]))
```

它的插桩位置比 `http_requests_total` 更外一层（`metrics.WrapHTTP` 包住整个 Gin 引擎），
因此统计到的是客户端真实感受到的耗时，包含 payload 解密与审计入队。

`outcome` 标签区分五种结局：

| outcome | 条件 |
| --- | --- |
| `success` | 2xx/3xx |
| `rejected` | 4xx |
| `failure` | 5xx、panic、或未正常返回 |
| `canceled` | 请求上下文被取消 |
| `preflight` | OPTIONS 204 |
| `redirect` | Gin 自动重定向（绕过中间件链） |

把 `failure` 与 `rejected` 分开，是为了不让客户端错误污染"服务端故障"的信号。

### 高基数的处理

`route` 标签用 `c.FullPath()`（路由模板）而不是 `c.Request.URL.Path`：

```go
func (m *Metrics) ObserveHTTP(method, route string, status int, duration time.Duration) {
	m.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.latency.WithLabelValues(method, route).Observe(duration.Seconds())
}
```

实际路径 `/api/v1/users/42` 会让每个用户 ID 都变成一个时间序列。
未匹配路由统一落到 `unmatched`：

```go
route := c.FullPath()
if route == "" {
	route = "unmatched"
}
```

### 依赖健康探测

`dependency_up` 由后台 goroutine 每 15 秒 ping 一次：

```go
func probeDependencies(ctx context.Context, sqlDB *sql.DB, redisClient *goredis.Client, metrics *observability.Metrics) {
	probe := func() {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		metrics.SetDependencyHealth("postgres", sqlDB.PingContext(pingCtx) == nil)
		metrics.SetDependencyHealth("redis", redisClient.Ping(pingCtx).Err() == nil)
	}
	probe()
	ticker := time.NewTicker(15 * time.Second)
	...
}
```

与 `/health/ready` 的区别：`ready` 是"现在能不能接流量"，`dependency_up` 是"过去 15 秒内
依赖是否稳定"。前者是二值探针，后者能画出时间序列并触发告警。

### 告警规则

`deploy/prometheus-alerts.yml` 提供 9 条开箱规则：

| 告警 | 表达式要点 | 级别 |
| --- | --- | --- |
| `KeelServerDown` | `up{job="keel-server"} == 0`，1 分钟 | critical |
| `PostgresUnavailable` | `dependency_up{component="postgres"} == 0` | critical |
| `RedisUnavailable` | `dependency_up{component="redis"} == 0` | critical |
| `High5xxRate` | 5xx 占比 > 1%，10 分钟 | warning |
| `HighP95Latency` | P95 > 500ms，10 分钟 | warning |
| `RefreshTokenReplayDetected` | `increase(auth_refresh_replays_total[5m]) > 0` | critical |
| `AuthorizationReloadFailing` | `increase(authz_reloads_total{result="error"}[10m]) > 0` | critical |
| `JobFailures` | `increase(job_runs_total{result="failed"}[15m]) > 0` | warning |
| `StorageFailures` | `increase(storage_failures_total[10m]) > 0` | warning |

`RefreshTokenReplayDetected` 是 critical 且**没有 `for:` 延迟**——任何一次重放都意味着
可能有攻击者持有有效副本，需要立即人工介入。

`authorizationReloadFailing` 同理：策略刷新失败会让实例长时间使用过期策略，
这在安全语义上是不可接受的。

## pprof

独立监听，默认地址 `127.0.0.1:6060`，路径与标准库一致：

```bash
# CPU 剖析 30 秒
go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=30

# 堆内存
go tool pprof http://127.0.0.1:6060/debug/pprof/heap

# goroutine 快照（看泄漏或阻塞）
curl -s http://127.0.0.1:6060/debug/pprof/goroutine?debug=1
```

handler 是显式注册在独立 mux 上的，`http.DefaultServeMux` 从不被服务：

```go
func newPProfHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	return mux
}
```

生产环境的默认约束：

- `app.env=production` + `pprof_enabled=true` + 未设 `pprof_allow_in_prod=true` → **启动失败**
- Compose 的 `full` profile 把 `PPROF_ADDR` 设为空字符串，即完全不监听

排障时的正确做法：不永久开启，而是临时开一个 `127.0.0.1:6060` 的监听，
用 SSH 隧道连过去，抓完关掉。

## OTel 追踪

OTLP gRPC 导出，配置在 `observability.otel_*`：

```yaml
observability:
  otel_enabled: true
  otel_endpoint: "otel-collector:4317"
  otel_insecure: false          # 生产应走 mTLS
  otel_sample_rate: 0.1         # 生产 10% 采样，本地 1.0
  otel_timeout: 10s
```

启用时 `otel_endpoint` 必填，`sample_rate` 必须在 `[0, 1]` 区间——两者都在 `Validate()` 检查。

启动装配：

```go
traceShutdown, err := observability.SetupTracing(ctx, observability.TraceOptions{
	Enabled: cfg.Observability.OTelEnabled, Endpoint: cfg.Observability.OTelEndpoint,
	Insecure: cfg.Observability.OTelInsecure, SampleRate: cfg.Observability.OTelSampleRate,
	Timeout: cfg.Observability.OTelTimeout.Duration, ServiceName: cfg.App.Name,
	Environment: cfg.App.Env,
})
```

采样器是 `ParentBased(TraceIDRatioBased(rate))`，批处理超时 5 秒，
resource 上带 `service.name` 与 `deployment.environment`。

span 由中间件产生，先以 `HTTP <method>` 命名，路由确定后改成 `METHOD <route>`：

```go
func TraceMiddleware(serviceName string) gin.HandlerFunc {
	tracer := otel.Tracer(serviceName)
	return func(c *gin.Context) {
		parent := otel.GetTextMapPropagator().Extract(c.Request.Context(),
			propagation.HeaderCarrier(c.Request.Header))
		ctx, span := tracer.Start(parent, "HTTP "+c.Request.Method, trace.WithSpanKind(trace.SpanKindServer))
		defer span.End()
		span.SetAttributes(
			attribute.String("http.request.method", c.Request.Method),
			attribute.String("url.path", c.Request.URL.Path),
			attribute.String("request.id", c.GetHeader("X-Request-ID")),
		)
		c.Request = c.Request.WithContext(ctx)
		c.Next()
		if route := c.FullPath(); route != "" {
			span.SetName(c.Request.Method + " " + route)
			span.SetAttributes(attribute.String("http.route", route))
		}
		...
	}
}
```

**span 上带了 `request.id`**，因此可以把日志、追踪、审计三者对齐。

### 请求 ID 贯穿

`middleware.RequestID()` 是第一条中间件：

```go
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := strings.TrimSpace(c.GetHeader("X-Request-ID"))
		if id == "" || len(id) > 100 {
			id = uuid.NewString()
		}
		ctx := contextx.WithRequestID(c.Request.Context(), id)
		c.Request = c.Request.WithContext(ctx)
		c.Header("X-Request-ID", id)
		c.Next()
	}
}
```

- 上游传了 `X-Request-ID` 就沿用（便于跨网关串联），超过 100 字符则重新生成，防注入
- 响应头回写 `X-Request-ID`，前端报错时能直接给出定位标识
- 该 ID 被审计中间件写入 `sys_logs.request_id`，被追踪中间件写入 span 属性

### 本地全栈

```bash
docker compose --env-file .env --profile observability up -d
```

- `otel-collector`：4317（gRPC）/ 4318（HTTP），批量处理后转发
- `tempo`：3200，追踪存储
- `prometheus`：`localhost:9091`，已配置抓取 `server:9090`
- `grafana`：`localhost:3000`，预置 overview dashboard 与 datasource 自动供给

## 排障路径

一条 5xx 或慢请求的定位顺序：

1. **响应头拿 `X-Request-ID`**，或从访问日志里取
2. **查审计**：`SELECT * FROM sys_logs WHERE request_id = '<id>' ORDER BY type;`
   一次请求会有 `request` 行；写操作还会有 `operation` 行共享同一 `request_id`
3. **看指标**：`http_server_handler_duration_seconds{route="/api/v1/users"}` 的 P99，
   以及 `authz_cache_total` 的命中率是否突然下降（策略重载会清空缓存）
4. **看追踪**：在 Tempo 里按 `request.id` 属性搜索，得到 span 瀑布图
5. **必要时开 pprof**：CPU 高就 profile，内存高就 heap，goroutine 数异常增长就 goroutine

## 延迟基线

在标准开发机（单实例、本地 PostgreSQL + Redis）上的实测值（rate=100/s × 60s × 2 轮，
取两轮最差，全部经 payload 加密）：

| 指标 | P50 | P95 | P99 | 目标 |
| --- | --- | --- | --- | --- |
| `GET` 全站 | 2.19 ms | 9.77 ms | 10.65 ms | P99 ≤ 20 ms |
| `GET /api/v1/users` | — | — | 4.09 ms | ≤ 20 ms |
| `GET /api/v1/roles` | — | — | 6.39 ms | ≤ 20 ms |
| `GET /api/v1/dict-types` | — | — | 2.04 ms | ≤ 20 ms |
| `GET /api/v1/logs?type=operation` | — | — | 11.17 ms | ≤ 20 ms |

登录是唯一超过 20ms 的常规接口：

| 指标 | P50 | P95 | P99 | 目标 |
| --- | --- | --- | --- | --- |
| `POST /api/v1/auth/login` | 65.9 ms | 68.2 ms | 69.4 ms | ≤ 300 ms |

登录耗时由 Argon2id 哈希主导（`m=64MB, t=3, p=2`）。这是**安全下限，不是性能缺陷**。
把参数调低能立刻让登录变快，代价是离线爆破成本下降几个数量级。

插桩本身的开销约 0.002ms（`BenchmarkHandlerInstrumentation`：950–1968 ns/op、
400 B/op、3 allocs/op），相对 0.5ms 预算可忽略。

## 压测注意事项

```bash
hey -n 2000 -c 20 -H "Authorization: Bearer $TOKEN" \
    http://127.0.0.1:8080/api/v1/users
```

上面这条命令**不会成功**：`/api/v1/*` 默认要求 `X-Payload` 密文头，
不带会返回 428。压测时二选一：

1. 压 `/health/ready`（不鉴权、不加密）验证基础链路
2. 用实现了 payload 握手的客户端，见 [应用层加密](/keel/guide/payload/) 的"调试方法"

第 2 种才是有效的接口压测，否则你测的只是"拒绝请求有多快"。

## 相关页面

- 运维端点的鉴权与暴露策略：[部署与运维](/keel/guide/deploy/)
- 审计日志如何支撑排障：[统一审计日志](/keel/guide/audit/)
- 授权缓存如何影响延迟：[权限：Casbin 三级授权](/keel/guide/rbac/)
