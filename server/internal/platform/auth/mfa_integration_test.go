package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/observability"
)

func newMFAIntegrationService(t *testing.T) (*Service, *gorm.DB, *redis.Client) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	if dsn == "" {
		t.Skip("TEST_DATABASE_DSN is not set")
	}
	redisAddr := os.Getenv("TEST_REDIS_ADDR")
	if redisAddr == "" {
		t.Skip("TEST_REDIS_ADDR is not set")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: gormlogger.Default.LogMode(gormlogger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(dsn); err != nil {
		t.Fatal(err)
	}
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr, DB: 14})
	if err := rdb.Ping(context.Background()).Err(); err != nil {
		t.Skipf("test redis unavailable: %v", err)
	}
	t.Cleanup(func() {
		_ = rdb.FlushDB(context.Background()).Err()
		_ = rdb.Close()
	})
	_ = rdb.FlushDB(context.Background()).Err()
	authConfig := config.AuthConfig{
		HashSecret: "mfa-integration-secret-0123456789", AccessTTL: config.Duration{Duration: 5 * time.Minute},
		RefreshTTL: config.Duration{Duration: time.Hour}, SessionAbsoluteTTL: config.Duration{Duration: time.Hour},
		MaxSessionsPerUser: 5, CookieName: "test_refresh", LoginMaxFailures: 20,
		LoginWindow: config.Duration{Duration: time.Minute}, PasswordMinLength: 12,
		MFA: config.MFAConfig{
			Enabled: true, Issuer: "Keel Test", EncryptionKey: "mfa-test-encryption-key-0123456789",
			ChallengeTTL: config.Duration{Duration: 5 * time.Minute}, RecoveryCodes: 6,
		},
	}
	service, err := NewService(db, rdb, authConfig, config.Features{}, observability.NewMetrics(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return service, db, rdb
}

func createMFAUser(t *testing.T, db *gorm.DB, suffix string) model.User {
	t.Helper()
	hash, err := HashPassword("MfaUser@Test123")
	if err != nil {
		t.Fatal(err)
	}
	user := model.User{
		TenantID: DefaultTenantID, Username: "mfa_test_" + suffix,
		PasswordHash: hash, Nickname: "MFA Test", Status: "enabled",
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Where("type = ? AND username = ?", "login", user.Username).Delete(&model.SysLog{}).Error
		_ = db.Where("user_id = ?", user.ID).Delete(&model.AuthRecoveryCode{}).Error
		_ = db.Where("user_id = ?", user.ID).Delete(&model.AuthFactor{}).Error
		_ = db.Unscoped().Delete(&user).Error
	})
	return user
}

func TestMFAEnrollmentVerificationAndRecovery(t *testing.T) {
	service, db, _ := newMFAIntegrationService(t)
	user := createMFAUser(t, db, "flow")
	ctx := context.Background()

	setup, err := service.SetupMFAForUser(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if setup.Secret == "" || setup.OTPAuthURL == "" {
		t.Fatal("expected TOTP setup payload")
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	recoveryCodes, err := service.ConfirmMFAForUser(ctx, user.ID, code)
	if err != nil {
		t.Fatal(err)
	}
	if len(recoveryCodes) != 6 {
		t.Fatalf("expected 6 recovery codes, got %d", len(recoveryCodes))
	}

	login, err := service.Login(ctx, user.Username, "MfaUser@Test123", "", "", "127.0.0.1", "mfa-test", "")
	if err != nil {
		t.Fatal(err)
	}
	if !login.MFARequired || login.MFAChallengeToken == "" || login.MFAChallengeType != MFAChallengeVerify {
		t.Fatalf("expected verify challenge: %#v", login)
	}
	if login.AccessToken != "" {
		t.Fatal("MFA challenge must not issue an access token")
	}

	if _, err := service.VerifyMFA(ctx, login.MFAChallengeToken, "000000", "127.0.0.1", "mfa-test"); !errors.Is(err, ErrMFACodeInvalid) {
		t.Fatalf("expected invalid code rejection, got %v", err)
	}
	if _, err := service.VerifyMFA(ctx, login.MFAChallengeToken, code, "127.0.0.1", "mfa-test"); !errors.Is(err, ErrMFAChallengeInvalid) {
		t.Fatalf("challenge must be consumed after the first attempt, got %v", err)
	}

	login, err = service.Login(ctx, user.Username, "MfaUser@Test123", "", "", "127.0.0.1", "mfa-test", "")
	if err != nil {
		t.Fatal(err)
	}
	verified, err := service.VerifyMFA(ctx, login.MFAChallengeToken, code, "127.0.0.1", "mfa-test")
	if err != nil {
		t.Fatal(err)
	}
	if verified.AccessToken == "" || verified.Profile.User.ID != user.ID {
		t.Fatalf("expected issued session after MFA, got %#v", verified)
	}

	login, err = service.Login(ctx, user.Username, "MfaUser@Test123", "", "", "127.0.0.1", "mfa-test", "")
	if err != nil {
		t.Fatal(err)
	}
	recovered, err := service.VerifyMFARecovery(ctx, login.MFAChallengeToken, recoveryCodes[0], "127.0.0.1", "mfa-test")
	if err != nil {
		t.Fatal(err)
	}
	if recovered.AccessToken == "" {
		t.Fatal("expected session after recovery code")
	}

	login, err = service.Login(ctx, user.Username, "MfaUser@Test123", "", "", "127.0.0.1", "mfa-test", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.VerifyMFARecovery(ctx, login.MFAChallengeToken, recoveryCodes[0], "127.0.0.1", "mfa-test"); !errors.Is(err, ErrMFACodeInvalid) {
		t.Fatal("recovery codes must be single-use")
	}

	info, err := service.SecurityInfo(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !info.MFAEnabled || info.RecoveryCodesRemaining != 5 {
		t.Fatalf("unexpected security info: %#v", info)
	}

	identity := model.AuthIdentity{TenantID: user.TenantID, Provider: "test-idp", Subject: "subject-" + user.Username, UserID: user.ID, Email: "mfa@example.com"}
	if err := db.Create(&identity).Error; err != nil {
		t.Fatal(err)
	}
	if err := service.UnlinkIdentity(ctx, user.ID, "test-idp"); err != nil {
		t.Fatal(err)
	}
	var remaining int64
	if err := db.Model(&model.AuthIdentity{}).Where("user_id = ?", user.ID).Count(&remaining).Error; err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatal("identity unlink did not remove the mapping")
	}
	if err := service.UnlinkIdentity(ctx, user.ID, "missing-idp"); err == nil {
		t.Fatal("expected missing identity unlink to fail")
	}

	if err := service.ResetMFA(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	passwordOnly, err := service.Login(ctx, user.Username, "MfaUser@Test123", "", "", "127.0.0.1", "mfa-test", "")
	if err != nil {
		t.Fatal(err)
	}
	if passwordOnly.MFARequired || passwordOnly.AccessToken == "" {
		t.Fatalf("MFA reset must restore password-only login: %#v", passwordOnly)
	}
}

func TestMFASuperEnrollmentChallenge(t *testing.T) {
	service, db, _ := newMFAIntegrationService(t)
	service.cfg.MFA.RequireSuper = true
	user := createMFAUser(t, db, "super")
	var role model.Role
	if err := db.Where("tenant_id = ? AND code = ?", DefaultTenantID, "super_admin").FirstOrCreate(&role, model.Role{
		TenantID: DefaultTenantID, Code: "super_admin", Name: "Super Admin", DataScope: "all", Status: "enabled",
	}).Error; err != nil {
		t.Fatal(err)
	}
	userRole := model.UserRole{TenantID: DefaultTenantID, UserID: user.ID, RoleID: role.ID}
	if err := db.Create(&userRole).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Where("user_id = ?", user.ID).Delete(&model.UserRole{}).Error })
	testMFAEnrollmentHTTP(t, service, user)
}

func TestMFAAttemptThrottling(t *testing.T) {
	service, db, rdb := newMFAIntegrationService(t)
	user := createMFAUser(t, db, "throttle")
	ctx := context.Background()
	setup, err := service.SetupMFAForUser(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(setup.Secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ConfirmMFAForUser(ctx, user.ID, code); err != nil {
		t.Fatal(err)
	}
	login, err := service.Login(ctx, user.Username, "MfaUser@Test123", "", "", "127.0.0.1", "mfa-test", "")
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < int(mfaMaxFailures); i++ {
		challenge, err := service.createMFAChallenge(ctx, user, MFAChallengeVerify)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := service.VerifyMFA(ctx, challenge, "000000", "127.0.0.1", "mfa-test"); !errors.Is(err, ErrMFACodeInvalid) {
			t.Fatalf("attempt %d expected invalid code, got %v", i, err)
		}
	}
	if _, err := service.VerifyMFA(ctx, login.MFAChallengeToken, code, "127.0.0.1", "mfa-test"); !errors.Is(err, ErrMFARateLimited) {
		t.Fatalf("expected rate limit, got %v", err)
	}
	ttl, err := rdb.TTL(ctx, service.mfaKey(user.ID)).Result()
	if err != nil || ttl <= 0 {
		t.Fatalf("expected bounded MFA failure key, ttl=%v err=%v", ttl, err)
	}
}
