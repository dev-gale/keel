package app

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlog "gorm.io/gorm/logger"

	"keel/server/internal/config"
	"keel/server/internal/modules/basic/job"
	"keel/server/internal/platform/auth"
	"keel/server/internal/platform/auth/token"
	"keel/server/internal/platform/authz"
	"keel/server/internal/platform/datascope"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/outbox"
	"keel/server/internal/platform/payload"
)

// Captured from the production router before splitting its domain wiring.
const productionRouteBaseline = `
DELETE /api/v1/apis/:id
DELETE /api/v1/auth/account/mfa
DELETE /api/v1/auth/oidc/:provider/link
DELETE /api/v1/auth/sessions/:id
DELETE /api/v1/dict-items/:id
DELETE /api/v1/dict-types/:id
DELETE /api/v1/files/:id
DELETE /api/v1/jobs/:id
DELETE /api/v1/menus/:id
DELETE /api/v1/orgs/:id
DELETE /api/v1/positions/:id
DELETE /api/v1/roles/:id
DELETE /api/v1/users/:id
GET /api/v1/apis
GET /api/v1/apis/options
GET /api/v1/auth/captcha
GET /api/v1/auth/me
GET /api/v1/auth/mfa/challenge
GET /api/v1/auth/oidc/:provider/callback
GET /api/v1/auth/oidc/:provider/login
GET /api/v1/auth/oidc/providers
GET /api/v1/auth/security
GET /api/v1/auth/sessions
GET /api/v1/dict-items
GET /api/v1/dict-types
GET /api/v1/dicts/:code
GET /api/v1/files
GET /api/v1/files/:id/download
GET /api/v1/job-runs/:id
GET /api/v1/jobs
GET /api/v1/jobs/:id/runs
GET /api/v1/logs
GET /api/v1/menus
GET /api/v1/menus/:id
GET /api/v1/orgs
GET /api/v1/positions
GET /api/v1/positions/options
GET /api/v1/roles
GET /api/v1/roles/:id
GET /api/v1/roles/options
GET /api/v1/skills
GET /api/v1/skills/:name
GET /api/v1/users
GET /api/v1/users/:id
GET /health/live
GET /health/ready
GET /llms.txt
GET /mcp
POST /api/v1/apis
POST /api/v1/auth/account/mfa/confirm
POST /api/v1/auth/account/mfa/setup
POST /api/v1/auth/login
POST /api/v1/auth/logout
POST /api/v1/auth/mfa/confirm
POST /api/v1/auth/mfa/enroll/confirm
POST /api/v1/auth/mfa/enroll/setup
POST /api/v1/auth/mfa/recovery
POST /api/v1/auth/mfa/setup
POST /api/v1/auth/mfa/verify
POST /api/v1/auth/oidc/:provider/link
POST /api/v1/auth/payload-key
POST /api/v1/auth/refresh
POST /api/v1/dict-items
POST /api/v1/dict-types
POST /api/v1/files
POST /api/v1/files/:id/download-ticket
POST /api/v1/files/:id/rescan
POST /api/v1/files/rescan-all
POST /api/v1/jobs
POST /api/v1/jobs/:id/trigger
POST /api/v1/menus
POST /api/v1/orgs
POST /api/v1/positions
POST /api/v1/roles
POST /api/v1/users
POST /api/v1/users/:id/mfa/reset
POST /api/v1/users/:id/reset-password
POST /api/v1/users/:id/revoke-sessions
POST /mcp
PUT /api/v1/apis/:id
PUT /api/v1/auth/password
PUT /api/v1/dict-items/:id
PUT /api/v1/dict-types/:id
PUT /api/v1/jobs/:id
PUT /api/v1/jobs/:id/status
PUT /api/v1/menus/:id
PUT /api/v1/orgs/:id
PUT /api/v1/positions/:id
PUT /api/v1/roles/:id
PUT /api/v1/roles/:id/menus
PUT /api/v1/roles/:id/status
PUT /api/v1/users/:id
PUT /api/v1/users/:id/roles
PUT /api/v1/users/:id/status
`

func TestProductionRouteBaseline(t *testing.T) {
	f := newRouterFixture(t)
	var got []string
	for _, route := range f.router.Routes() {
		got = append(got, route.Method+" "+route.Path)
	}
	slices.Sort(got)
	if want := baselineRoutes(); !slices.Equal(got, want) {
		t.Fatalf("production routes changed: got %d, want %d\nmissing: %v\nunexpected: %v", len(got), len(want), routeDifference(want, got), routeDifference(got, want))
	}
}

func baselineRoutes() []string {
	return strings.Split(strings.TrimSpace(productionRouteBaseline), "\n")
}

func routeDifference(a, b []string) []string {
	var difference []string
	for _, route := range a {
		if !slices.Contains(b, route) {
			difference = append(difference, route)
		}
	}
	return difference
}

func TestProductionRouteRegistry(t *testing.T) {
	f := newRouterFixture(t)
	// The fixture deliberately omits auth, root routes, and ticket redemption.
	if err := verifyRouteRegistry(f.router, f.db, f.logger); err != nil {
		t.Fatalf("explicit registry exceptions were not honored: %v", err)
	}
	// An entry with the right path but the wrong method must not pass.
	f.sql.missing = "POST /api/v1/files/:id/download-ticket"
	if err := verifyRouteRegistry(f.router, f.db, f.logger); err == nil || !strings.Contains(err.Error(), f.sql.missing) {
		t.Fatalf("missing ticket issuance permission should fail startup, got %v", err)
	}
}

func TestProductionRouterBoundaries(t *testing.T) {
	f := newRouterFixture(t)
	for _, tc := range []struct {
		name, method, path, origin, bearer, body, contains string
		status                                             int
	}{
		{name: "live", method: "GET", path: "/health/live", status: 200, contains: `"status":"ok"`},
		{name: "ready", method: "GET", path: "/health/ready", status: 200, contains: `"redis":true`},
		{name: "llms", method: "GET", path: "/llms.txt", status: 200, contains: "GET /api/v1/skills"},
		{name: "fallback", method: "GET", path: "/no-such-route", status: 404, contains: "route not found"},
		{name: "payload before bearer", method: "GET", path: "/api/v1/auth/sessions", status: 428},
		{name: "payload before policy", method: "GET", path: "/api/v1/skills", status: 428},
		{name: "ticket issuance requires payload", method: "POST", path: "/api/v1/files/4/download-ticket", status: 428},
		{name: "OIDC providers require payload", method: "GET", path: "/api/v1/auth/oidc/providers", status: 428},
		{name: "OIDC login exempt", method: "GET", path: "/api/v1/auth/oidc/example/login", status: 404, contains: "OIDC is not enabled"},
		{name: "OIDC callback exempt", method: "GET", path: "/api/v1/auth/oidc/example/callback", status: 404, contains: "OIDC is not enabled"},
		{name: "canonical ticket route", method: "GET", path: "/api/v1/files/4/download/?ticket=not-a-ticket", status: 401},
		{name: "CORS preflight before route auth", method: "OPTIONS", path: "/mcp", origin: contractOrigin, status: 204},
		{name: "MCP Origin before bearer", method: "POST", path: "/mcp", origin: "https://denied.example", status: 403},
		{name: "MCP bearer", method: "POST", path: "/mcp", origin: contractOrigin, status: 401},
		{name: "MCP GET", method: "GET", path: "/mcp", status: 405},
		{name: "MCP initialize without payload or route policy", method: "POST", path: "/mcp", origin: contractOrigin,
			bearer: contractBearer, body: `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, contains: "keel-mcp", status: 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := f.request(t, tc.method, tc.path, tc.origin, tc.bearer, tc.body, tc.status)
			if !strings.Contains(w.Body.String(), tc.contains) || w.Header().Get(payload.Header) != "" || w.Header().Get("X-Request-ID") != "router-contract" {
				t.Fatalf("unexpected unencrypted response: %s %v", w.Body, w.Header())
			}
			if tc.origin == contractOrigin && w.Header().Get("Access-Control-Allow-Origin") != contractOrigin {
				t.Fatal("missing allowed CORS origin")
			}
			if tc.method == "OPTIONS" && !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "MCP-Protocol-Version") {
				t.Fatal("missing MCP preflight header")
			}
			if tc.method == "GET" && tc.path == "/mcp" && w.Header().Get("Allow") != "POST" {
				t.Fatal("missing MCP Allow header")
			}
		})
	}
	metrics := httptest.NewRecorder()
	f.metrics.Handler().ServeHTTP(metrics, httptest.NewRequest("GET", "/metrics", nil))
	const measured = `http_server_handler_duration_seconds_count{method="GET",outcome="rejected",route="/api/v1/files/:id/download"} 1`
	if !strings.Contains(metrics.Body.String(), measured+"\n") {
		t.Fatal("outer HTTP metrics did not observe the canonical download route")
	}
	f.closeAudit() // Drain asynchronous audit writes before reading the log buffer.
	if !strings.Contains(f.logs.String(), `"route":"/api/v1/files/:id/download"`) || strings.Contains(f.logs.String(), "not-a-ticket") {
		t.Fatal("request log must contain the download template but not the ticket")
	}
}

func TestProductionRouterRecovery(t *testing.T) {
	f := newRouterFixture(t)
	const path = "/contract/recovery-probe"
	f.router.GET(path, func(*gin.Context) { panic("contract probe") })
	f.request(t, "GET", path, contractOrigin, "", "", 500)
	f.closeAudit()
	var recovered bool
	for _, row := range f.sql.auditRows {
		if slices.Contains(row, driver.Value(path)) && slices.Contains(row, driver.Value(int64(500))) &&
			slices.Contains(row, driver.Value("router-contract")) && slices.Contains(row, driver.Value("failed")) {
			recovered = true
		}
	}
	if !recovered || !strings.Contains(f.logs.String(), `"status":500`) || !strings.Contains(f.logs.String(), `"request_id":"router-contract"`) {
		t.Fatal("request ID, logger and audit must observe the status from inner recovery")
	}
}

func TestProductionRouterNavigationAndTickets(t *testing.T) {
	f := newRouterFixture(t)
	peer := newDownloadPayloadPeer(t, f.handler, "router-handshake")
	request := func(method, path, bearer string, status int) string {
		t.Helper()
		return string(peer.requestWithoutBody(t, f.handler, method, path, bearer, "router-contract", status))
	}
	const callSkills = `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_skills","arguments":{}}}`
	const issue = "/api/v1/files/4/download-ticket"

	request("GET", "/api/v1/auth/sessions", "", 401)
	request("GET", "/api/v1/auth/sessions", contractBearer, 200) // No sys_apis grant.
	request("GET", "/api/v1/skills", "", 401)
	request("GET", "/api/v1/skills", contractBearer, 403)
	request("POST", issue, "", 401)
	request("POST", issue, contractBearer, 403)
	w := f.request(t, "POST", "/mcp", contractOrigin, contractBearer, callSkills, 200)
	if !strings.Contains(w.Body.String(), `"code":-32003`) {
		t.Fatalf("MCP tool must enforce its REST permission: %s", w.Body)
	}

	// Reload the real Casbin service from the role/menu/API join. The cached
	// bearer belongs to an ordinary user; there is no IsSuper bypass.
	f.sql.granted = true
	if err := f.authz.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if body := request("GET", "/api/v1/skills", contractBearer, 200); !strings.Contains(body, "backup-ops") {
		t.Fatalf("granted skills route returned %s", body)
	}
	w = f.request(t, "POST", "/mcp", contractOrigin, contractBearer, callSkills, 200)
	if !strings.Contains(w.Body.String(), "backup-ops") || w.Header().Get(payload.Header) != "" {
		t.Fatalf("granted MCP tool returned %s %v", w.Body, w.Header())
	}
	request("GET", "/api/v1/logs", contractBearer, 403) // Unrelated menu permission.

	var issued struct{ Data struct{ Ticket string } }
	if err := json.Unmarshal([]byte(request("POST", issue, contractBearer, 200)), &issued); err != nil || issued.Data.Ticket == "" {
		t.Fatalf("issuance returned no ticket: %v", err)
	}
	path := "/api/v1/files/4/download/?ticket=" + issued.Data.Ticket
	w = f.request(t, "GET", path, "", "", "", 200)
	if w.Body.String() != contractFile || w.Header().Get(payload.Header) != "" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Disposition") == "" {
		t.Fatalf("ticket did not return a non-cacheable, unencrypted attachment: %v", w.Header())
	}
	f.request(t, "GET", path, "", "", "", 401)
	f.closeAudit()
	if strings.Contains(f.logs.String(), issued.Data.Ticket) {
		t.Fatal("request log leaked ticket")
	}
}

func TestProductionAssemblyRejectsDuplicates(t *testing.T) {
	f := newRouterFixture(t)
	for _, key := range []string{"system_heartbeat", "cleanup_logs", "cleanup_files", "scan_pending_files", "cleanup_jobs"} {
		if err := f.scheduler.ValidateTarget(job.TypeGo, key); err != nil {
			t.Errorf("builtin %q not installed: %v", key, err)
		}
	}
	logger := slog.New(slog.DiscardHandler)
	_, err := job.NewModule(nil, nil, nil, config.JobsConfig{}, nil, logger, []job.Builtin{{Key: "cleanup_jobs"}})
	if err == nil || !strings.Contains(err.Error(), `duplicate builtin job key "cleanup_jobs"`) {
		t.Fatalf("duplicate job accepted: %v", err)
	}
	handlers := authz.NewService(nil, nil, logger, nil).OutboxHandlers()
	if _, err := newOutboxWorker(nil, outbox.WorkerOptions{}, handlers, handlers); err == nil || !strings.Contains(err.Error(), outbox.AuthzReload) {
		t.Fatalf("duplicate event accepted: %v", err)
	}
}

const (
	contractOrigin = "https://console.example"
	contractBearer = "router-fixture-bearer"
	contractSecret = "router-fixture-secret"
	contractFile   = "fixture attachment"
)

type routerFixture struct {
	router     *gin.Engine
	handler    http.Handler
	db         *gorm.DB
	sql        *routerSQL
	authz      *authz.Service
	scheduler  *job.Scheduler
	metrics    *observability.Metrics
	logger     *slog.Logger
	logs       *bytes.Buffer
	closeAudit func()
}

func newRouterFixture(t *testing.T) routerFixture {
	t.Helper()
	t.Setenv("KEEL_SKILLS_DIR", testSkillsDir)
	mode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(mode) })
	store := &routerSQL{}
	pool := sql.OpenDB(store)
	t.Cleanup(func() { _ = pool.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{Logger: gormlog.Discard})
	if err != nil {
		t.Fatal(err)
	}
	redisClient := redis.NewClient(&redis.Options{Dialer: func(context.Context, string, string) (net.Conn, error) {
		return nil, fmt.Errorf("router contract must not dial Redis")
	}})
	redisClient.AddHook(&routerRedis{})
	t.Cleanup(func() { _ = redisClient.Close() })
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	cfg := &Config{}
	cfg.App.CORSOrigins = []string{contractOrigin}
	cfg.Auth.HashSecret = contractSecret
	cfg.Storage = config.StorageConfig{DefaultProvider: "local", LocalRoot: t.TempDir(), MaxUploadMB: 1}
	cfg.Scanning.Engine = "noop"
	if err := os.WriteFile(filepath.Join(cfg.Storage.LocalRoot, "fixture.txt"), []byte(contractFile), 0o600); err != nil {
		t.Fatal(err)
	}
	metrics := observability.NewMetrics()
	authModule, err := auth.NewModule(t.Context(), db, redisClient, cfg.Auth, cfg.App.CORSOrigins, metrics, logger)
	if err != nil {
		t.Fatal(err)
	}
	authzService := authz.NewService(db, redisClient, logger, metrics)
	if err := authzService.Reload(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	scope := datascope.NewResolver(db)
	basic, err := newBasic(cfg, db, redisClient, scope, outbox.NewRepository(db), metrics, logger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(basic.audit.Service.Close)
	router, err := buildRouter(cfg, db, pool, redisClient, logger, metrics, authModule, authzService, scope, basic)
	if err != nil {
		t.Fatal(err)
	}
	return routerFixture{
		router: router, handler: wrapRouter(router, metrics), db: db, sql: store,
		authz: authzService, scheduler: basic.job.Scheduler, metrics: metrics, logger: logger, logs: &logs, closeAudit: basic.audit.Service.Close,
	}
}

func (f routerFixture) request(t *testing.T, method, path, origin, bearer, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("X-Request-ID", "router-contract")
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	if bearer != "" {
		r.Header.Set("Authorization", "Bearer "+bearer)
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: got HTTP %d, want %d: %s", method, r.URL.Path, w.Code, status, w.Body)
	}
	return w
}

// The fixtures terminate at the SQL driver and Redis command hook. This keeps
// the real middleware, SQL policy loader and handlers in the request path while
// making it impossible for these tests to connect to a running service.
type routerSQL struct {
	granted   bool
	missing   string
	auditRows [][]driver.Value // Written by the audit consumer; inspect only after Close.
}

func (s *routerSQL) Connect(context.Context) (driver.Conn, error) { return &routerSQLConn{s}, nil }
func (*routerSQL) Driver() driver.Driver                          { return nil }

type routerSQLConn struct{ fixture *routerSQL }

func (*routerSQLConn) Prepare(string) (driver.Stmt, error) {
	return nil, fmt.Errorf("unexpected prepare")
}
func (*routerSQLConn) Close() error              { return nil }
func (*routerSQLConn) Begin() (driver.Tx, error) { return routerTx{}, nil }
func (*routerSQLConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return routerTx{}, nil
}

type routerTx struct{}

func (routerTx) Commit() error   { return nil }
func (routerTx) Rollback() error { return nil }

func (c *routerSQLConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	rows := func(columns string, values ...[]driver.Value) (driver.Rows, error) {
		return &routerRows{strings.Fields(columns), values}, nil
	}
	switch {
	case strings.HasPrefix(query, `SELECT * FROM "sys_apis"`):
		var entries [][]driver.Value
		for _, key := range baselineRoutes() {
			method, path, _ := strings.Cut(key, " ")
			if !strings.HasPrefix(path, "/api/v1/") || strings.HasPrefix(path, "/api/v1/auth/") || key == "GET /api/v1/files/:id/download" {
				continue
			}
			if key == c.fixture.missing {
				method = "PATCH"
			}
			entries = append(entries, []driver.Value{method, path, "Fixture", "Fixture API"})
		}
		return rows("method path group_name name", entries...)
	case strings.HasPrefix(query, "SELECT ur.user_id, ur.role_id FROM sys_user_roles"):
		return rows("user_id role_id", []driver.Value{int64(11), int64(22)})
	case strings.HasPrefix(query, "SELECT rm.role_id, a.path, a.method FROM sys_role_menus") &&
		strings.Contains(query, "JOIN sys_menu_apis") && strings.Contains(query, "JOIN sys_apis"):
		if c.fixture.granted {
			return rows("role_id path method",
				[]driver.Value{int64(22), "/api/v1/skills", "GET"},
				[]driver.Value{int64(22), issueDownloadRoute, "POST"})
		}
		return rows("role_id path method")
	case strings.HasPrefix(query, "SELECT r.id AS role_id, r.code, r.data_scope FROM sys_user_roles"):
		return rows("role_id code data_scope", []driver.Value{int64(22), "operator", "self"})
	case strings.HasPrefix(query, `SELECT "org_id" FROM "sys_role_orgs"`):
		return rows("org_id")
	case strings.HasPrefix(query, `SELECT * FROM "auth_sessions"`):
		return rows("id")
	case strings.HasPrefix(query, `SELECT count(*) FROM "sys_files"`) && strings.Contains(query, "scope_user.id ="):
		return rows("count", []driver.Value{int64(1)})
	case strings.HasPrefix(query, `SELECT * FROM "sys_files"`):
		return rows("id uploader_id status scan_status provider object_key original_name mime size_bytes",
			[]driver.Value{int64(4), int64(11), "active", "clean", "local", "fixture.txt", "fixture.txt", "text/plain", int64(len(contractFile))})
	case strings.HasPrefix(query, `INSERT INTO "sys_logs"`):
		values := make([]driver.Value, 0, len(args))
		for _, arg := range args {
			values = append(values, arg.Value)
		}
		c.fixture.auditRows = append(c.fixture.auditRows, values)
		return rows("id", []driver.Value{int64(1)})
	default:
		return nil, fmt.Errorf("unexpected fixture SQL: %s", query)
	}
}

type routerRows struct {
	columns []string
	values  [][]driver.Value
}

func (r *routerRows) Columns() []string { return r.columns }
func (*routerRows) Close() error        { return nil }
func (r *routerRows) Next(dst []driver.Value) error {
	if len(r.values) == 0 {
		return io.EOF
	}
	copy(dst, r.values[0])
	r.values = r.values[1:]
	return nil
}

type routerRedis struct{ ticketKey, ticketClaims string }

func (*routerRedis) DialHook(next redis.DialHook) redis.DialHook { return next }
func (*routerRedis) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (h *routerRedis) ProcessHook(_ redis.ProcessHook) redis.ProcessHook {
	return func(_ context.Context, cmd redis.Cmder) error {
		switch cmd.Name() {
		case "get":
			switch cmd.Args()[1] {
			case "authz:version":
				cmd.(*redis.StringCmd).SetVal("0")
			case "auth:access:" + token.NewManager(contractSecret).Hash(contractBearer):
				body, err := json.Marshal(auth.AccessTokenInfo{UserID: 11, SessionID: 33, ExpiresAt: time.Now().Add(time.Minute)})
				if err != nil {
					return err
				}
				cmd.(*redis.StringCmd).SetVal(string(body))
			default:
				return redis.Nil
			}
		case "mget":
			cmd.(*redis.SliceCmd).SetVal([]any{"0", "0"})
		case "ping":
			cmd.(*redis.StatusCmd).SetVal("PONG")
		case "set":
			h.ticketKey, h.ticketClaims = cmd.Args()[1].(string), string(cmd.Args()[2].([]byte))
			cmd.(*redis.BoolCmd).SetVal(true)
		case "getdel":
			if cmd.Args()[1] != h.ticketKey || h.ticketKey == "" {
				return redis.Nil
			}
			cmd.(*redis.StringCmd).SetVal(h.ticketClaims)
			h.ticketKey, h.ticketClaims = "", ""
		default:
			return fmt.Errorf("unexpected fixture Redis command: %s", cmd.Name())
		}
		return nil
	}
}
