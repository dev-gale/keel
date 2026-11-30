package session

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth/token"
	"keel/server/internal/platform/database"
)

type recordRedisCommands struct{ names []string }

func (*recordRedisCommands) DialHook(next redis.DialHook) redis.DialHook { return next }

func (h *recordRedisCommands) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		h.names = append(h.names, cmd.Name())
		return next(ctx, cmd)
	}
}

func (*recordRedisCommands) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func TestAuthenticateWarmRedisBatches(t *testing.T) {
	s, user := newIntegrationSession(t)
	ctx := t.Context()
	login, err := s.Issue(ctx, IssueOptions{User: user})
	if err != nil {
		t.Fatal(err)
	}
	info, err := s.Authenticate(ctx, login.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	hook := &recordRedisCommands{}
	s.redis.AddHook(hook)
	if _, err := s.Authenticate(ctx, login.AccessToken); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(hook.names, []string{"get", "mget"}) {
		t.Fatalf("warm Redis commands = %v", hook.names)
	}
	for _, key := range []string{userVersionKey(user.ID), tenantVersionKey(user.TenantID)} {
		if err := s.redis.Del(ctx, key).Err(); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Authenticate(ctx, login.AccessToken); err != nil {
			t.Fatalf("missing %s: %v", key, err)
		}
	}
	if err := s.redis.Set(ctx, sessionVersionKey(info.SessionID), "1", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Authenticate(ctx, login.AccessToken); !errors.Is(err, ErrSessionRevoked) {
		t.Fatalf("revoked session: %v", err)
	}
}

func newIntegrationSession(t testing.TB) (*Service, model.User) {
	t.Helper()
	dsn, addr := os.Getenv("TEST_DATABASE_DSN"), os.Getenv("TEST_REDIS_ADDR")
	if dsn == "" || addr == "" {
		t.Skip("set TEST_DATABASE_DSN and TEST_REDIS_ADDR")
	}
	if err := database.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	rdb := redis.NewClient(&redis.Options{Addr: addr, DB: 12})
	t.Cleanup(func() { _ = rdb.Close() })
	if err := rdb.Ping(t.Context()).Err(); err != nil {
		t.Fatal(err)
	}
	code := fmt.Sprintf("x1_session_%d", time.Now().UnixNano())
	tenant := model.Tenant{Name: code, Code: code, Status: "enabled"}
	tenant.TenantID = 1
	if err := db.Create(&tenant).Error; err != nil {
		t.Fatal(err)
	}
	user := model.User{Username: code, Status: "enabled", PasswordHash: "unused"}
	user.TenantID = tenant.ID
	t.Cleanup(func() {
		_ = db.Exec("DELETE FROM outbox_events WHERE tenant_id = ?", tenant.ID).Error
		_ = db.Where("type = ? AND tenant_id = ?", "login", tenant.ID).Delete(&model.SysLog{}).Error
		_ = db.Unscoped().Delete(&user).Error
		_ = db.Unscoped().Delete(&tenant).Error
	})
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	cfg := &config.AuthConfig{
		AccessTTL: config.Duration{Duration: time.Minute}, RefreshTTL: config.Duration{Duration: time.Hour},
		SessionAbsoluteTTL: config.Duration{Duration: time.Hour}, MaxSessionsPerUser: 100,
	}
	return New(db, rdb, cfg, config.Features{}, token.NewManager(code), nil, slog.Default()), user
}

func TestRefreshReconcileInterruptedPublication(t *testing.T) {
	s, user := newIntegrationSession(t)
	ctx := t.Context()
	login, err := s.Issue(ctx, IssueOptions{User: user})
	if err != nil {
		t.Fatal(err)
	}
	info, err := s.Authenticate(ctx, login.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.db.Model(&model.AuthSession{}).Where("id = ?", info.SessionID).
		UpdateColumn("access_pending_at", time.Now().Add(-2*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if err := s.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	assertRefreshRevoked(t, s, info.SessionID)
	if _, err := s.Authenticate(ctx, login.AccessToken); !errors.Is(err, ErrSessionRevoked) {
		t.Fatalf("interrupted session remains usable: %v", err)
	}
}

func BenchmarkAuthenticateWarm(b *testing.B) {
	s, user := newIntegrationSession(b)
	ctx := b.Context()
	b.StopTimer()
	login, err := s.Issue(ctx, IssueOptions{User: user})
	if err != nil {
		b.Fatal(err)
	}
	info, err := s.Authenticate(ctx, login.AccessToken)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		_ = s.redis.Del(context.Background(), accessPrefix+s.tokens.Hash(login.AccessToken), sessionIndex(info.SessionID),
			sessionVersionKey(info.SessionID), userVersionKey(user.ID), tenantVersionKey(user.TenantID)).Err()
	})
	b.StartTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := s.Authenticate(ctx, login.AccessToken); err != nil {
				b.Error(err)
				return
			}
		}
	})
}

func TestCreateSessionFailurePoints(t *testing.T) {
	for _, point := range []string{"refresh", "profile", "lua"} {
		t.Run(point, func(t *testing.T) {
			s, user := newIntegrationSession(t)
			ctx := t.Context()
			fault := errors.New("injected " + point + " failure")
			opts := IssueOptions{User: user}
			var sid int64
			if point == "refresh" || point == "lua" {
				err := s.db.Callback().Create().Before("gorm:create").Register("test:issue", func(db *gorm.DB) {
					if db.Statement.Table != "auth_refresh_tokens" {
						return
					}
					sid = db.Statement.Dest.(*model.AuthRefreshToken).SessionID
					if point == "refresh" {
						_ = db.AddError(fault)
					} else {
						_ = db.AddError(s.redis.Set(ctx, sessionIndex(sid), "wrong type", time.Minute).Err())
					}
				})
				if err != nil {
					t.Fatal(err)
				}
			} else {
				opts.ProfileAfter = func(context.Context) (Profile, error) { return Profile{}, fault }
			}
			result, err := s.Issue(ctx, opts)
			if err == nil || result != nil {
				t.Fatalf("failure returned credentials or no error: %v %v", result, err)
			}
			var rows []model.AuthSession
			if err := s.db.Where("user_id = ?", user.ID).Find(&rows).Error; err != nil {
				t.Fatal(err)
			}
			if point == "lua" {
				if !errors.Is(err, ErrSessionRevoked) || len(rows) != 1 || rows[0].RevokedAt == nil {
					t.Fatalf("expected compensated session: %#v, %v", rows, err)
				}
				assertRefreshRevoked(t, s, sid)
			} else if len(rows) != 0 || !errors.Is(err, fault) {
				t.Fatalf("expected rollback: %#v, %v", rows, err)
			}
			if keys := s.redis.Keys(ctx, accessPrefix+"*").Val(); len(keys) != 0 {
				t.Fatalf("unexpected access tokens: %v", keys)
			}
		})
	}
}

func TestRefreshPublicationRollbackAndLuaFailure(t *testing.T) {
	s, user := newIntegrationSession(t)
	ctx := t.Context()
	login, err := s.Issue(ctx, IssueOptions{User: user})
	if err != nil {
		t.Fatal(err)
	}
	info, err := s.Authenticate(ctx, login.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	oldKey := accessPrefix + s.tokens.Hash(login.AccessToken)
	t.Cleanup(func() {
		_ = s.redis.Del(context.Background(), oldKey, sessionIndex(info.SessionID), sessionVersionKey(info.SessionID),
			userVersionKey(user.ID), tenantVersionKey(user.TenantID), revokedPrefix+s.tokens.Hash(login.AccessToken)).Err()
	})
	fault := errors.New("injected rotation rollback")
	if err := s.db.Callback().Update().Before("gorm:update").Register("test:refresh", func(db *gorm.DB) {
		if db.Statement.Table == "auth_sessions" {
			_ = db.AddError(fault)
		}
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, login.RefreshToken, "", ""); !errors.Is(err, fault) {
		t.Fatalf("expected rotation rollback: %v", err)
	}
	if err := s.db.Callback().Update().Remove("test:refresh"); err != nil {
		t.Fatal(err)
	}
	var refreshes []model.AuthRefreshToken
	if err := s.db.Where("session_id = ?", info.SessionID).Find(&refreshes).Error; err != nil {
		t.Fatal(err)
	}
	if len(refreshes) != 1 || refreshes[0].UsedAt != nil || refreshes[0].ReplacedByID != nil {
		t.Fatalf("rotation escaped rollback: %#v", refreshes)
	}
	keys, err := s.redis.SMembers(ctx, sessionIndex(info.SessionID)).Result()
	if err != nil || len(keys) != 1 || keys[0] != oldKey {
		t.Fatalf("unexpected session index after rollback: %v, %v", keys, err)
	}
	if err := s.redis.Set(ctx, sessionIndex(info.SessionID), "wrong type", time.Minute).Err(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Refresh(ctx, login.RefreshToken, "", ""); !errors.Is(err, ErrSessionRevoked) {
		t.Fatalf("expected revoked session after failed publication: %v", err)
	}
	assertRefreshRevoked(t, s, info.SessionID)
	for _, key := range s.redis.Keys(ctx, accessPrefix+"*").Val() {
		if key != oldKey {
			t.Fatalf("SET escaped failed SADD: %s", key)
		}
	}
}

func assertRefreshRevoked(t *testing.T, s *Service, sid int64) {
	t.Helper()
	var count int64
	if err := s.db.Model(&model.AuthRefreshToken{}).Where("session_id = ? AND revoked_at IS NULL", sid).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("active refresh tokens for revoked session: %d, %v", count, err)
	}
}

func TestRevokeDuringSessionIssue(t *testing.T) {
	s, user := newIntegrationSession(t)
	ctx := t.Context()
	previous, err := s.Issue(ctx, IssueOptions{User: user})
	if err != nil {
		t.Fatal(err)
	}
	info, err := s.Authenticate(ctx, previous.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 8; i++ {
			var current model.User
			if err := s.db.First(&current, user.ID).Error; err != nil {
				t.Error(err)
				return
			}
			login, err := s.Issue(ctx, IssueOptions{User: current})
			if errors.Is(err, ErrSessionRevoked) {
				continue
			}
			if err != nil {
				t.Error(err)
				return
			}
			t.Cleanup(func() {
				_ = s.redis.Del(context.Background(), accessPrefix+s.tokens.Hash(login.AccessToken)).Err()
			})
		}
	}()
	close(start)
	result, err := s.RevokeUserSessions(ctx, user.ID, "concurrency_test")
	wg.Wait()
	if err != nil || result.Revoked < 1 || !result.PendingPurge {
		t.Fatalf("invalid revoke result %+v, %v", result, err)
	}
	t.Cleanup(func() {
		_ = s.redis.Del(context.Background(), accessPrefix+s.tokens.Hash(previous.AccessToken), sessionIndex(info.SessionID),
			sessionVersionKey(info.SessionID), userVersionKey(user.ID), tenantVersionKey(user.TenantID)).Err()
	})
	if _, err := s.Authenticate(ctx, previous.AccessToken); !errors.Is(err, ErrSessionRevoked) {
		t.Fatalf("pre-revocation token accepted: %v", err)
	}
	var count int64
	if err := s.db.Model(&model.AuthSession{}).Where("user_id = ? AND user_sv = 0 AND revoked_at IS NULL", user.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("active sessions with old version: %d, %v", count, err)
	}
}
