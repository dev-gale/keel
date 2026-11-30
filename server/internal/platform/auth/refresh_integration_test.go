package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/observability"
)

func TestRefreshTokenConcurrencyAndReplay(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	redisAddr := os.Getenv("TEST_REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "127.0.0.1:6379"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr, DB: 15})
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("test redis unavailable: %v", err)
	}
	t.Cleanup(func() {
		_ = rdb.FlushDB(ctx).Err()
		_ = rdb.Close()
	})
	_ = rdb.FlushDB(ctx).Err()

	username := "refresh_test_" + time.Now().Format("20060102150405")
	password := "Integration@Test123"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	user := model.User{TenantID: DefaultTenantID, Username: username, PasswordHash: hash, Nickname: "refresh test", Status: "enabled"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Where("type = ? AND username = ?", "login", username).Delete(&model.SysLog{}).Error
		_ = db.Unscoped().Delete(&user).Error
	})

	authConfig := config.AuthConfig{
		HashSecret: "integration-test-secret-0123456789", AccessTTL: config.Duration{Duration: 5 * time.Minute},
		RefreshTTL: config.Duration{Duration: time.Hour}, SessionAbsoluteTTL: config.Duration{Duration: time.Hour},
		MaxSessionsPerUser: 5, CookieName: "test_refresh", LoginMaxFailures: 20,
		LoginWindow: config.Duration{Duration: time.Minute}, PasswordMinLength: 12,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	service, err := NewService(db, rdb, authConfig, config.Features{}, observability.NewMetrics(), logger)
	if err != nil {
		t.Fatal(err)
	}
	login, err := service.Login(ctx, username, password, "", "", "127.0.0.1", "integration-test", "")
	if err != nil {
		t.Fatal(err)
	}
	if login.RefreshToken == "" {
		t.Fatal("expected refresh token")
	}

	const concurrency = 8
	start := make(chan struct{})
	results := make(chan error, concurrency)
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := service.Refresh(ctx, login.RefreshToken, "127.0.0.1", "integration-test")
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)

	success := 0
	for err := range results {
		if err == nil {
			success++
			continue
		}
		if !errors.Is(err, ErrRefreshReplay) && !errors.Is(err, ErrRefreshInvalid) {
			t.Fatalf("unexpected refresh error: %v", err)
		}
	}
	if success != 1 {
		t.Fatalf("concurrent refresh must have exactly one success, got %d", success)
	}
	var session model.AuthSession
	if err := db.Where("user_id = ?", user.ID).Order("id DESC").First(&session).Error; err != nil {
		t.Fatal(err)
	}
	if session.RevokedAt == nil {
		t.Fatal("refresh token replay must revoke the session")
	}
}
