package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"keel/server/internal/config"
	"keel/server/internal/shared/contextx"
)

const defaultTenantSetting = "app.tenant_id"

type tenantDBKey struct{}

type TenantManager struct {
	runtimeDSN string
	cfg        config.DatabaseConfig
	maxOpen    int
	maxIdle    int
	poolLimit  int
	dialSlots  chan struct{}
	mu         sync.Mutex
	pools      map[int64]*tenantPool
	control    *sql.DB
	closed     bool
}

type tenantPool struct {
	orm      *gorm.DB
	db       *sql.DB
	borrowed int
	lastUse  time.Time
	pinned   bool
}

type limitedConnector struct {
	driver.Connector
	slots chan struct{}
}

func (c limitedConnector) Connect(ctx context.Context) (driver.Conn, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
		return c.Connector.Connect(ctx)
	}
}

func NewTenantManager(cfg config.DatabaseConfig, _ bool) (*TenantManager, error) {
	if cfg.RuntimeDSN == "" {
		return &TenantManager{}, nil
	}
	if _, err := tenantDSN(cfg.RuntimeDSN, 0); err != nil {
		return nil, fmt.Errorf("invalid runtime database DSN: %w", err)
	}
	maxOpen := cfg.TenantMaxOpenConns
	if maxOpen <= 0 {
		maxOpen = 10
		if cfg.MaxOpenConns > 0 {
			maxOpen = min(maxOpen, cfg.MaxOpenConns)
		}
	}
	maxIdle := 2
	if cfg.TenantMaxIdleConns != nil {
		maxIdle = *cfg.TenantMaxIdleConns
	} else if cfg.MaxIdleConns > 0 {
		maxIdle = min(maxIdle, cfg.MaxIdleConns)
	}
	budget := cfg.TenantConnBudget
	if budget <= 0 {
		budget = 200
	}
	maxOpen = min(maxOpen, budget)
	cold := cfg.TenantColdConnects
	if cold <= 0 {
		cold = 4
	}
	return &TenantManager{
		runtimeDSN: cfg.RuntimeDSN, cfg: cfg, maxOpen: maxOpen, maxIdle: min(maxIdle, maxOpen),
		poolLimit: budget / maxOpen, dialSlots: make(chan struct{}, cold), pools: make(map[int64]*tenantPool),
	}, nil
}

func (m *TenantManager) Enabled() bool { return m.runtimeDSN != "" }

func (m *TenantManager) ControlSQL() *sql.DB { return m.control }

func (m *TenantManager) Stats() sql.DBStats {
	m.mu.Lock()
	defer m.mu.Unlock()
	var total sql.DBStats
	for _, pool := range m.pools {
		stats := pool.db.Stats()
		total.WaitCount += stats.WaitCount
		total.WaitDuration += stats.WaitDuration
		total.InUse += stats.InUse
		total.Idle += stats.Idle
		total.OpenConnections += stats.OpenConnections
	}
	return total
}

func (m *TenantManager) ForTenant(tenantID int64) (*gorm.DB, error) {
	if !m.Enabled() {
		return nil, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	pool, err := m.poolLocked(tenantID)
	if err != nil {
		return nil, err
	}
	// A caller with a direct GORM handle owns it until manager shutdown.
	pool.pinned = true
	return pool.orm, nil
}

func (m *TenantManager) poolLocked(tenantID int64) (*tenantPool, error) {
	if m.closed {
		return nil, errors.New("tenant database manager is closed")
	}
	if tenantID <= 0 {
		return nil, errors.New("tenant id is required for the runtime database")
	}
	if pool, ok := m.pools[tenantID]; ok {
		pool.lastUse = time.Now()
		return pool, nil
	}
	if len(m.pools) == m.poolLimit {
		var oldest *tenantPool
		var oldestID int64
		for id, pool := range m.pools {
			if pool.pinned || pool.borrowed > 0 || pool.db.Stats().InUse > 0 {
				continue
			}
			if oldest == nil || pool.lastUse.Before(oldest.lastUse) {
				oldest, oldestID = pool, id
			}
		}
		if oldest == nil {
			return nil, errors.New("tenant database connection budget exhausted")
		}
		if err := oldest.db.Close(); err != nil {
			delete(m.pools, oldestID)
			return nil, err
		}
		delete(m.pools, oldestID)
	}
	dsn, err := tenantDSN(m.runtimeDSN, tenantID)
	if err != nil {
		return nil, err
	}
	pgxCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	sqlDB := sql.OpenDB(limitedConnector{stdlib.GetConnector(*pgxCfg), m.dialSlots})
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: sqlDB}), &gorm.Config{
		Logger: sqlLogger(m.cfg), DisableAutomaticPing: true,
	})
	if err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	sqlDB.SetMaxOpenConns(m.maxOpen)
	sqlDB.SetMaxIdleConns(m.maxIdle)
	sqlDB.SetConnMaxLifetime(poolLifetime(m.cfg))
	sqlDB.SetConnMaxIdleTime(poolIdleTime(m.cfg))
	pool := &tenantPool{orm: db, db: sqlDB, lastUse: time.Now()}
	m.pools[tenantID] = pool
	return pool, nil
}

func (m *TenantManager) borrow(tenantID int64) (*sql.DB, func(), error) {
	m.mu.Lock()
	pool, err := m.poolLocked(tenantID)
	if err != nil {
		m.mu.Unlock()
		return nil, nil, err
	}
	pool.borrowed++
	m.mu.Unlock()
	return pool.db, func() {
		m.mu.Lock()
		pool.borrowed--
		m.mu.Unlock()
	}, nil
}

func (m *TenantManager) Close() error {
	m.mu.Lock()
	m.closed = true
	pools := m.pools
	m.pools = nil
	m.mu.Unlock()
	var firstErr error
	for _, pool := range pools {
		if err := pool.db.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func tenantDSN(base string, tenantID int64) (string, error) {
	parsed, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	if parsed.Scheme != "postgres" && parsed.Scheme != "postgresql" {
		return "", fmt.Errorf("runtime DSN must be a postgres URL")
	}
	query := parsed.Query()
	if tenantID > 0 {
		query.Set("options", fmt.Sprintf("-c %s=%d", defaultTenantSetting, tenantID))
	} else {
		query.Del("options")
	}
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func WithTenantDB(ctx context.Context, db *gorm.DB) context.Context {
	return context.WithValue(ctx, tenantDBKey{}, db)
}

func FromContext(ctx context.Context, fallback *gorm.DB) *gorm.DB {
	if db, ok := ctx.Value(tenantDBKey{}).(*gorm.DB); ok && db != nil {
		return db
	}
	return fallback
}

type controlContextKey struct{}

func WithControl(ctx context.Context) context.Context {
	return context.WithValue(ctx, controlContextKey{}, true)
}

func isControl(ctx context.Context) bool {
	value, _ := ctx.Value(controlContextKey{}).(bool)
	return value
}

type tenantConnPool struct {
	control *sql.DB
	manager *TenantManager
}

func (p *tenantConnPool) db(ctx context.Context) (*sql.DB, func(), error) {
	if isControl(ctx) || !p.manager.Enabled() {
		return p.control, func() {}, nil
	}
	principal, ok := contextx.PrincipalFrom(ctx)
	if !ok || principal.TenantID == 0 {
		return p.control, func() {}, nil
	}
	return p.manager.borrow(principal.TenantID)
}

func (p *tenantConnPool) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	db, release, err := p.db(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return db.PrepareContext(ctx, query)
}
func (p *tenantConnPool) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	db, release, err := p.db(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return db.ExecContext(ctx, query, args...)
}
func (p *tenantConnPool) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	db, release, err := p.db(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return db.QueryContext(ctx, query, args...)
}
func (p *tenantConnPool) QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row {
	db, release, err := p.db(ctx)
	if err != nil {
		// Returning a row backed by the control DB would bypass RLS; fail the query instead.
		return p.control.QueryRowContext(ctx, "SELECT 1 WHERE false")
	}
	defer release()
	return db.QueryRowContext(ctx, query, args...)
}
func (p *tenantConnPool) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	db, release, err := p.db(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	return db.BeginTx(ctx, opts)
}

func OpenTenantAware(cfg config.DatabaseConfig, production bool) (*gorm.DB, *TenantManager, error) {
	manager, err := NewTenantManager(cfg, production)
	if err != nil {
		return nil, nil, err
	}
	control, err := Open(cfg, production)
	if err != nil {
		_ = manager.Close()
		return nil, nil, err
	}
	if !manager.Enabled() {
		return control, manager, nil
	}
	controlSQL, err := control.DB()
	if err != nil {
		_ = manager.Close()
		return nil, nil, err
	}
	manager.control = controlSQL
	pool := &tenantConnPool{control: controlSQL, manager: manager}
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{Logger: sqlLogger(cfg)})
	if err != nil {
		_ = manager.Close()
		_ = controlSQL.Close()
		return nil, nil, err
	}
	return db, manager, nil
}
