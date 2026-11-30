package observability

import (
	"context"
	"crypto/tls"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/credentials"
)

type Metrics struct {
	registry                 *prometheus.Registry
	requests                 *prometheus.CounterVec
	latency                  *prometheus.HistogramVec
	loginFailures            prometheus.Counter
	tokenReplay              prometheus.Counter
	authzReloads             *prometheus.CounterVec
	jobRuns                  *prometheus.CounterVec
	storageFailures          prometheus.Counter
	fileScans                *prometheus.CounterVec
	dependencyUp             *prometheus.GaugeVec
	outboxFailures           prometheus.Counter
	dictInvalidationFailures prometheus.Counter
	sessionRevokes           prometheus.Gauge
	handlerLatency           *prometheus.HistogramVec
	redisCommands            *prometheus.CounterVec
	redisDuration            *prometheus.HistogramVec
	authzCache               *prometheus.CounterVec
	authzEnforce             prometheus.Histogram
	auditDropped             prometheus.Counter
	auditWrites              *prometheus.CounterVec
}

func NewMetrics() *Metrics {
	registry := prometheus.NewRegistry()
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total", Help: "Total HTTP requests.",
	}, []string{"method", "route", "status"})
	latency := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "http_request_duration_seconds", Help: "HTTP request latency.", Buckets: prometheus.DefBuckets,
	}, []string{"method", "route"})
	loginFailures := prometheus.NewCounter(prometheus.CounterOpts{Name: "auth_login_failures_total", Help: "Failed login attempts."})
	tokenReplay := prometheus.NewCounter(prometheus.CounterOpts{Name: "auth_refresh_replays_total", Help: "Detected refresh token replays."})
	authzReloads := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "authz_reloads_total", Help: "Casbin policy reloads."}, []string{"result"})
	jobRuns := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "job_runs_total", Help: "Job executions."}, []string{"result"})
	storageFailures := prometheus.NewCounter(prometheus.CounterOpts{Name: "storage_failures_total", Help: "Storage operation failures."})
	fileScans := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "file_scans_total", Help: "File security scan results."}, []string{"result"})
	dependencyUp := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "dependency_up", Help: "Whether a required dependency is reachable."}, []string{"component"})
	outboxFailures := prometheus.NewCounter(prometheus.CounterOpts{Name: "outbox_failed_total", Help: "Outbox events that exceeded the retry limit."})
	dictInvalidationFailures := prometheus.NewCounter(prometheus.CounterOpts{Name: "dict_cache_invalidation_failed_total", Help: "Dictionary cache version updates that failed."})
	sessionRevokes := prometheus.NewGauge(prometheus.GaugeOpts{Name: "session_revoke_pending", Help: "Session revocation events awaiting Redis cleanup."})
	handlerLatency := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "http_server_handler_duration_seconds", Help: "Time spent inside the complete HTTP handler.",
		Buckets: []float64{.001, .002, .003, .005, .008, .010, .012, .015, .018, .020, .025, .030, .050, .075, .100, .150, .200, .300, .500, 1, 2, 10, 30, 60},
	}, []string{"method", "route", "outcome"})
	redisCommands := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "redis_commands_total", Help: "Redis commands by operation."}, []string{"operation"})
	redisDuration := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: "redis_batch_duration_seconds", Help: "Redis command or pipeline duration by operation.", Buckets: []float64{.0001, .00025, .0005, .001, .002, .005, .01, .02, .05, .1, .5, 1, 3}}, []string{"operation"})
	authzCache := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "authz_cache_total", Help: "Casbin decision cache lookups."}, []string{"result"})
	authzEnforce := prometheus.NewHistogram(prometheus.HistogramOpts{Name: "authz_enforce_duration_seconds", Help: "Time spent in Casbin Enforce on a cache miss.", Buckets: []float64{.00001, .000025, .00005, .0001, .00025, .0005, .001, .002, .005, .01, .02}})
	auditDropped := prometheus.NewCounter(prometheus.CounterOpts{Name: "audit_queue_dropped_total", Help: "Audit rows rejected by the queue."})
	auditWrites := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "audit_queue_writes_total", Help: "Audit queue database write attempts."}, []string{"kind", "result"})
	for _, op := range []string{"access.lookup", "sv.check", "session.issue"} {
		redisCommands.WithLabelValues(op)
		redisDuration.WithLabelValues(op)
	}
	for _, label := range []string{"miss", "hit"} {
		authzCache.WithLabelValues(label)
	}
	for _, label := range []string{"success", "error"} {
		auditWrites.WithLabelValues("single", label)
		auditWrites.WithLabelValues("batch", label)
	}
	registry.MustRegister(handlerLatency, redisCommands, redisDuration, authzCache, authzEnforce, auditDropped, auditWrites)
	registry.MustRegister(requests, latency, loginFailures, tokenReplay, authzReloads, jobRuns, storageFailures, fileScans, dependencyUp, outboxFailures, dictInvalidationFailures, sessionRevokes,
		prometheus.NewGoCollector(), prometheus.NewProcessCollector(prometheus.ProcessCollectorOpts{}))
	return &Metrics{
		registry: registry, requests: requests, latency: latency, loginFailures: loginFailures,
		tokenReplay: tokenReplay, authzReloads: authzReloads, jobRuns: jobRuns, storageFailures: storageFailures,
		fileScans: fileScans, dependencyUp: dependencyUp, outboxFailures: outboxFailures, sessionRevokes: sessionRevokes,
		dictInvalidationFailures: dictInvalidationFailures,
		handlerLatency:           handlerLatency, redisCommands: redisCommands, redisDuration: redisDuration,
		authzCache: authzCache, authzEnforce: authzEnforce, auditDropped: auditDropped, auditWrites: auditWrites,
	}
}

func (m *Metrics) ObserveRedis(operation string, commands int, elapsed time.Duration) {
	m.redisCommands.WithLabelValues(operation).Add(float64(commands))
	m.redisDuration.WithLabelValues(operation).Observe(elapsed.Seconds())
}

func (m *Metrics) AuthzCacheLookup(hit bool) {
	result := "miss"
	if hit {
		result = "hit"
	}
	m.authzCache.WithLabelValues(result).Inc()
}

func (m *Metrics) ObserveEnforce(elapsed time.Duration) { m.authzEnforce.Observe(elapsed.Seconds()) }
func (m *Metrics) AuditDropped()                        { m.auditDropped.Inc() }
func (m *Metrics) AuditWrite(err error)                 { m.auditWrite("single", err) }
func (m *Metrics) AuditBatchWrite(err error)            { m.auditWrite("batch", err) }

func (m *Metrics) auditWrite(kind string, err error) {
	result := "success"
	if err != nil {
		result = "error"
	}
	m.auditWrites.WithLabelValues(kind, result).Inc()
}

func (m *Metrics) RegisterAuditDepth(depth func() int) {
	m.registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "audit_queue_depth", Help: "Rows waiting in the audit queue.",
	}, func() float64 { return float64(depth()) }))
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

func (m *Metrics) ObserveHTTP(method, route string, status int, duration time.Duration) {
	m.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
	m.latency.WithLabelValues(method, route).Observe(duration.Seconds())
}

func (m *Metrics) LoginFailed()   { m.loginFailures.Inc() }
func (m *Metrics) TokenReplayed() { m.tokenReplay.Inc() }
func (m *Metrics) AuthzReloaded(result string) {
	m.authzReloads.WithLabelValues(result).Inc()
}
func (m *Metrics) JobFinished(result string)       { m.jobRuns.WithLabelValues(result).Inc() }
func (m *Metrics) StorageFailed()                  { m.storageFailures.Inc() }
func (m *Metrics) FileScanned(result string)       { m.fileScans.WithLabelValues(result).Inc() }
func (m *Metrics) OutboxFailed()                   { m.outboxFailures.Inc() }
func (m *Metrics) DictInvalidationFailed()         { m.dictInvalidationFailures.Inc() }
func (m *Metrics) SetSessionRevokePending(n int64) { m.sessionRevokes.Set(float64(n)) }
func (m *Metrics) SetDependencyHealth(component string, up bool) {
	value := 0.0
	if up {
		value = 1.0
	}
	m.dependencyUp.WithLabelValues(component).Set(value)
}

func (m *Metrics) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "unmatched"
		}
		m.ObserveHTTP(c.Request.Method, route, c.Writer.Status(), time.Since(start))
	}
}

type TraceShutdown func(context.Context) error

type TraceOptions struct {
	Enabled     bool
	Endpoint    string
	Insecure    bool
	SampleRate  float64
	Timeout     time.Duration
	ServiceName string
	Environment string
}

func SetupTracing(ctx context.Context, opts TraceOptions) (TraceShutdown, error) {
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(propagation.TraceContext{}, propagation.Baggage{}))
	if !opts.Enabled || opts.Endpoint == "" {
		return func(context.Context) error { return nil }, nil
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 10 * time.Second
	}
	exporterOptions := []otlptracegrpc.Option{
		otlptracegrpc.WithEndpoint(opts.Endpoint),
		otlptracegrpc.WithTimeout(opts.Timeout),
	}
	if opts.Insecure {
		exporterOptions = append(exporterOptions, otlptracegrpc.WithInsecure())
	} else {
		exporterOptions = append(exporterOptions, otlptracegrpc.WithTLSCredentials(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})))
	}
	exporter, err := otlptracegrpc.New(ctx, exporterOptions...)
	if err != nil {
		return nil, err
	}
	sampler := sdktrace.ParentBased(sdktrace.TraceIDRatioBased(opts.SampleRate))
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(5*time.Second)),
		sdktrace.WithSampler(sampler),
		sdktrace.WithResource(resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceName(opts.ServiceName),
			attribute.String("deployment.environment", opts.Environment),
		)),
	)
	otel.SetTracerProvider(provider)
	return provider.Shutdown, nil
}

func TraceMiddleware(serviceName string) gin.HandlerFunc {
	tracer := otel.Tracer(serviceName)
	return func(c *gin.Context) {
		parent := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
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
		status := c.Writer.Status()
		span.SetAttributes(attribute.Int("http.response.status_code", status))
		if status >= 500 {
			span.SetStatus(codes.Error, http.StatusText(status))
		}
	}
}
