package authz

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
	"gorm.io/gorm"

	"keel/server/internal/platform/database"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/outbox"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
	"keel/server/internal/shared/response"
)

const (
	reloadChannel = "authz:reload"
	versionKey    = "authz:version"
	reloadTimeout = 5 * time.Second
)

const casbinModel = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = g(r.sub, p.sub) && keyMatch2(r.obj, p.obj) && (r.act == p.act || p.act == "*")
`

type Service struct {
	db          *gorm.DB
	redis       *redis.Client
	logger      *slog.Logger
	metrics     *observability.Metrics
	snapshot    atomic.Pointer[policySnapshot]
	version     atomic.Int64
	needsReload atomic.Bool
	lastFull    atomic.Int64
	reloadMu    sync.Mutex
	reloadGroup singleflight.Group
}

type decisionKey struct {
	tenantID, userID int64
	method, route    string
}

type policySnapshot struct {
	enforcer *casbin.Enforcer
	policies map[string]methodPatterns
	mu       sync.RWMutex
	cache    map[decisionKey]bool
}

func newPolicySnapshot(enforcer *casbin.Enforcer) *policySnapshot {
	return &policySnapshot{enforcer: enforcer, policies: indexPolicies(enforcer), cache: make(map[decisionKey]bool)}
}

func (s *policySnapshot) decide(key decisionKey, metrics *observability.Metrics) (bool, error) {
	s.mu.RLock()
	allowed, cached := s.cache[key]
	s.mu.RUnlock()
	if metrics != nil {
		metrics.AuthzCacheLookup(cached)
	}
	if cached {
		return allowed, nil
	}
	start := time.Now()
	allowed, err := s.enforce("u:"+strconv.FormatInt(key.userID, 10), key.route, key.method)
	if metrics != nil {
		metrics.ObserveEnforce(time.Since(start))
	}
	if err == nil {
		s.mu.Lock()
		if len(s.cache) < 50_000 {
			s.cache[key] = allowed
		}
		s.mu.Unlock()
	}
	return allowed, err
}

type userRoleRow struct {
	UserID int64
	RoleID int64
}

type policyRow struct {
	RoleID int64
	Path   string
	Method string
}

func NewService(db *gorm.DB, redisClient *redis.Client, logger *slog.Logger, metrics *observability.Metrics) *Service {
	return &Service{db: db, redis: redisClient, logger: logger, metrics: metrics}
}

func (s *Service) Start(ctx context.Context) error {
	if err := s.Reload(ctx, false); err != nil {
		return err
	}
	go s.watch(ctx)
	return nil
}

func (s *Service) Reload(ctx context.Context, notify bool) error {
	if err := s.refresh(ctx, 0, true); err != nil {
		return err
	}
	if notify {
		return s.publishReload(ctx)
	}
	return nil
}

func (s *Service) refresh(ctx context.Context, version int64, force bool) error {
	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()
	if !force && version <= s.version.Load() && !s.needsReload.Load() {
		return nil
	}
	enforcer, err := s.build(ctx)
	if err != nil {
		s.needsReload.Store(true)
		if s.metrics != nil {
			s.metrics.AuthzReloaded("error")
		}
		s.logger.Error("reload authorization policy failed", "error", err)
		return err
	}
	s.snapshot.Store(newPolicySnapshot(enforcer))
	if version > s.version.Load() {
		s.version.Store(version)
	}
	s.lastFull.Store(time.Now().Unix())
	s.needsReload.Store(false)
	if s.metrics != nil {
		s.metrics.AuthzReloaded("success")
	}
	return nil
}

func (s *Service) publishReload(ctx context.Context) error {
	version, err := s.redis.Incr(ctx, versionKey).Result()
	if err != nil {
		return fmt.Errorf("bump authz version: %w", err)
	}
	if err := s.redis.Publish(ctx, reloadChannel, version).Err(); err != nil {
		return fmt.Errorf("publish authz reload: %w", err)
	}
	return nil
}

func (s *Service) EnqueueReload(ctx context.Context, tenantID int64) error {
	if _, ok := uow.Tx(ctx); !ok {
		return uow.ErrNoTransaction
	}
	if err := outbox.NewRepository(s.db).Enqueue(ctx, outbox.Event{
		TenantID: tenantID, Kind: outbox.AuthzReload, Payload: []byte("{}"),
	}); err != nil {
		return err
	}
	uow.AfterCommit(ctx, func() {
		reloadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), reloadTimeout)
		defer cancel()
		_ = s.Reload(reloadCtx, false)
	})
	return nil
}

func (s *Service) HandleReload(ctx context.Context, _ outbox.Event) error {
	return s.Reload(ctx, true)
}

func (s *Service) build(ctx context.Context) (*casbin.Enforcer, error) {
	m, err := model.NewModelFromString(casbinModel)
	if err != nil {
		return nil, err
	}
	enforcer, err := casbin.NewEnforcer(m)
	if err != nil {
		return nil, err
	}
	var userRoles []userRoleRow
	var policies []policyRow
	// A process-wide snapshot needs the control connection even on a tenant request.
	if err := s.db.WithContext(database.WithControl(ctx)).Transaction(func(tx *gorm.DB) error {
		if err := tx.Table("sys_user_roles ur").
			Select("ur.user_id, ur.role_id").
			Joins("JOIN sys_roles r ON r.id = ur.role_id AND r.tenant_id = ur.tenant_id").
			Where("r.status = 'enabled' AND r.deleted_at IS NULL").
			Scan(&userRoles).Error; err != nil {
			return err
		}
		return tx.Table("sys_role_menus rm").
			Select("rm.role_id, a.path, a.method").
			Joins("JOIN sys_roles r ON r.id = rm.role_id AND r.tenant_id = rm.tenant_id").
			Joins("JOIN sys_menus mn ON mn.id = rm.menu_id AND mn.tenant_id = rm.tenant_id").
			Joins("JOIN sys_menu_apis ma ON ma.menu_id = mn.id AND ma.tenant_id = mn.tenant_id").
			Joins("JOIN sys_apis a ON a.id = ma.api_id AND a.tenant_id = ma.tenant_id").
			Where("r.status = 'enabled' AND r.deleted_at IS NULL AND mn.status = 'enabled' AND mn.deleted_at IS NULL AND a.status = 'enabled' AND a.deleted_at IS NULL").
			Scan(&policies).Error
	}, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}); err != nil {
		return nil, err
	}
	for _, row := range userRoles {
		if _, err := enforcer.AddNamedGroupingPolicy("g", "u:"+strconv.FormatInt(row.UserID, 10), "r:"+strconv.FormatInt(row.RoleID, 10)); err != nil {
			return nil, err
		}
	}
	for _, row := range policies {
		if _, err := enforcer.AddNamedPolicy("p", "r:"+strconv.FormatInt(row.RoleID, 10), row.Path, row.Method); err != nil {
			return nil, err
		}
	}
	return enforcer, nil
}

func (s *Service) catchUp(ctx context.Context, version int64) error {
	for version > s.version.Load() || s.needsReload.Load() {
		result := s.reloadGroup.DoChan(versionKey, func() (any, error) {
			reloadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), reloadTimeout)
			defer cancel()
			return nil, s.refresh(reloadCtx, version, false)
		})
		select {
		case <-ctx.Done():
			return ctx.Err()
		case res := <-result:
			if res.Err != nil {
				return res.Err
			}
		}
	}
	return nil
}

func (s *Service) watch(ctx context.Context) {
	pubsub := s.redis.Subscribe(ctx, reloadChannel)
	defer pubsub.Close()
	channel := pubsub.Channel()
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case message, ok := <-channel:
			if !ok {
				channel = nil
				continue
			}
			version, err := strconv.ParseInt(message.Payload, 10, 64)
			if err == nil {
				_ = s.catchUp(ctx, version)
			}
		case <-ticker.C:
			version, _ := s.redis.Get(ctx, versionKey).Int64()
			if time.Now().Unix()-s.lastFull.Load() > 300 {
				_ = s.refresh(ctx, version, true)
			} else {
				_ = s.catchUp(ctx, version)
			}
		}
	}
}

func (s *Service) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := s.Authorize(c.Request.Context(), c.Request.Method, c.FullPath()); err != nil {
			response.Fail(c, err)
			return
		}
		c.Next()
	}
}

// Authorize checks a registered REST permission for the request principal.
func (s *Service) Authorize(ctx context.Context, method, path string) error {
	principal, ok := contextx.PrincipalFrom(ctx)
	if !ok {
		return apperror.Unauthorized("authentication required")
	}
	if principal.IsSuper {
		return nil
	}
	// During a Redis outage the in-memory snapshot remains usable. A known
	// reload failure must be repaired before serving authorization decisions.
	version, _ := s.redis.Get(ctx, versionKey).Int64()
	if err := s.catchUp(ctx, version); err != nil {
		return apperror.New(apperror.CodeUnavailable, 503, "authorization service unavailable")
	}
	snapshot := s.snapshot.Load()
	if snapshot == nil {
		return apperror.New(apperror.CodeUnavailable, 503, "authorization service unavailable")
	}
	allowed, err := snapshot.decide(decisionKey{principal.TenantID, principal.UserID, method, path}, s.metrics)
	if err != nil {
		return apperror.Internal(err)
	}
	if !allowed {
		return apperror.Forbidden("permission denied")
	}
	return nil
}
