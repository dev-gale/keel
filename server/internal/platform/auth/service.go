package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth/captcha"
	"keel/server/internal/platform/auth/mfa"
	"keel/server/internal/platform/auth/oidc"
	"keel/server/internal/platform/auth/platform"
	"keel/server/internal/platform/auth/session"
	"keel/server/internal/platform/auth/token"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/outbox"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
)

// mfaMaxFailures is exposed for the packaged tests.
const mfaMaxFailures = mfa.MaxFailures

// Service is the authentication facade. It owns login orchestration and
// forwards everything else to the focused sub-services.
type Service struct {
	db        *gorm.DB
	redis     *redis.Client
	cfg       *config.AuthConfig
	features  config.Features
	tokens    *token.Manager
	metrics   *observability.Metrics
	logger    *slog.Logger
	dummyHash string

	sessions   *session.Service
	captchas   *captcha.Service
	mfa        *mfa.Service
	platform   *platform.Service
	identities *oidc.Identities
}

func NewService(db *gorm.DB, redisClient *redis.Client, cfg config.AuthConfig, features config.Features, metrics *observability.Metrics, logger *slog.Logger) (*Service, error) {
	dummyHash, err := HashPassword("not-a-real-password-123!")
	if err != nil {
		return nil, err
	}
	cfgPtr := &cfg
	tokens := token.NewManager(cfg.HashSecret)
	sessions := session.New(db, redisClient, cfgPtr, features, tokens, metrics, logger)
	captchas := captcha.New(redisClient, cfgPtr, tokens, metrics)
	mfaService := mfa.NewService(mfa.Deps{
		DB: db, Redis: redisClient, Config: cfgPtr, Tokens: tokens,
		Sessions: sessions, Revoker: sessions, Roles: sessions, Audit: sessions,
		Failures: captchas, VerifyPassword: VerifyPassword,
	})
	platformService := platform.NewService(db, features, sessions)
	sessions.UsePlatformProfiles(platformService)
	return &Service{
		db: db, redis: redisClient, cfg: cfgPtr, features: features,
		tokens: tokens, metrics: metrics, logger: logger, dummyHash: dummyHash,
		sessions: sessions, captchas: captchas, mfa: mfaService, platform: platformService,
		identities: oidc.NewIdentities(db),
	}, nil
}

func (s *Service) Config() config.AuthConfig { return *s.cfg }

func (s *Service) Login(ctx context.Context, username, password, captchaID, captchaCode, ip, userAgent, deviceName string) (*LoginResult, error) {
	return s.LoginWithTenant(ctx, "", username, password, captchaID, captchaCode, ip, userAgent, deviceName)
}

func (s *Service) LoginWithTenant(ctx context.Context, tenantCode, username, password, captchaID, captchaCode, ip, userAgent, deviceName string) (*LoginResult, error) {
	username = strings.TrimSpace(strings.ToLower(username))
	tenantCode = strings.TrimSpace(strings.ToLower(tenantCode))
	if tenantCode == "" {
		tenantCode = "default"
	}
	var tenant model.Tenant
	if err := s.db.WithContext(ctx).Where("code = ? AND status = 'enabled' AND (expires_at IS NULL OR expires_at > now())", tenantCode).First(&tenant).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}
	if !s.features.TenantEnabled && tenant.ID != DefaultTenantID {
		return nil, ErrInvalidCredentials
	}
	rateKey := tenantCode + ":" + username
	if !s.captchas.Allowed(ctx, ip, rateKey) {
		return nil, ErrLoginRateLimited
	}
	if !s.captchas.Verify(ctx, captchaID, captchaCode) {
		return nil, ErrCaptchaInvalid
	}

	var user model.User
	err := s.db.WithContext(ctx).Where("tenant_id = ? AND username = ?", tenant.ID, username).First(&user).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		s.logger.Error("load login user", "error", err)
		return nil, err
	}
	if err != nil || !VerifyPassword(password, user.PasswordHash) {
		if err != nil {
			_ = VerifyPassword(password, s.dummyHash)
		}
		s.captchas.RecordFailure(ctx, ip, rateKey)
		s.sessions.WriteLoginLog(ctx, tenant.ID, username, false, "invalid_credentials", ip, userAgent, nil)
		return nil, ErrInvalidCredentials
	}
	if user.Status != "enabled" {
		s.captchas.RecordFailure(ctx, ip, rateKey)
		s.sessions.WriteLoginLog(ctx, tenant.ID, username, false, "account_disabled", ip, userAgent, nil)
		return nil, ErrAccountDisabled
	}
	s.captchas.ClearFailures(ctx, ip, rateKey)

	return s.CompleteAuthentication(ctx, user, ip, userAgent, deviceName, "password")
}

// CompleteAuthentication applies the MFA policy and either buffers a challenge
// or mints a session. It is the OIDC login completion entry point too.
func (s *Service) CompleteAuthentication(ctx context.Context, user model.User, ip, userAgent, deviceName, method string) (*LoginResult, error) {
	profile, _, err := s.sessions.LoadProfile(ctx, user)
	if err != nil {
		s.logger.Error("build login profile", "user_id", user.ID, "error", err)
		return nil, err
	}
	required, challengeType, err := s.mfa.Requirement(ctx, user, profile.Roles)
	if err != nil {
		return nil, err
	}
	if required {
		challengeToken, err := s.mfa.CreateChallenge(ctx, user, challengeType)
		if err != nil {
			return nil, err
		}
		s.sessions.WriteLoginLog(ctx, user.TenantID, user.Username, false, "mfa_"+challengeType, ip, userAgent, nil)
		return &LoginResult{
			MFARequired: true, MFAChallengeType: challengeType, MFAChallengeToken: challengeToken,
		}, nil
	}
	return s.sessions.Issue(ctx, session.IssueOptions{
		User: user, Method: method,
		IP: ip, UserAgent: userAgent, DeviceName: deviceName,
	})
}

func (s *Service) Refresh(ctx context.Context, refreshRaw, ip, userAgent string) (*LoginResult, error) {
	return s.sessions.Refresh(ctx, refreshRaw, ip, userAgent)
}

func (s *Service) Logout(ctx context.Context, sessionID int64, reason string) error {
	return s.sessions.Logout(ctx, sessionID, reason)
}

func (s *Service) RevokeUserSessions(ctx context.Context, userID int64, reason string) error {
	_, err := s.sessions.RevokeUserSessions(ctx, userID, reason)
	return err
}

func (s *Service) RevokeUsersSessions(ctx context.Context, userIDs []int64, reason string) error {
	_, err := s.sessions.RevokeUsersSessions(ctx, userIDs, reason)
	return err
}

func (s *Service) RevokeTenantSessions(ctx context.Context, tenantID int64, reason string) error {
	_, err := s.sessions.RevokeTenantSessions(ctx, tenantID, reason)
	return err
}

func (s *Service) HandleSessionPurge(ctx context.Context, event outbox.Event) error {
	return s.sessions.HandlePurge(ctx, event)
}

func (s *Service) ReconcileSessions(ctx context.Context) error { return s.sessions.Reconcile(ctx) }

func (s *Service) Authenticate(ctx context.Context, raw string) (AccessTokenInfo, error) {
	return s.sessions.Authenticate(ctx, raw)
}

func (s *Service) Sessions(ctx context.Context, userID, currentSessionID int64) ([]SessionView, error) {
	return s.sessions.Sessions(ctx, userID, currentSessionID)
}

func (s *Service) RevokeSession(ctx context.Context, userID, sessionID int64) error {
	return s.sessions.RevokeSession(ctx, userID, sessionID)
}

func (s *Service) Profile(ctx context.Context, userID, tenantID int64, platformSession bool) (Profile, error) {
	return s.sessions.Profile(ctx, userID, tenantID, platformSession)
}

func (s *Service) ChangePassword(ctx context.Context, userID int64, oldPassword, newPassword string) error {
	ctx = database.WithControl(ctx)
	if err := ValidatePassword(newPassword, s.cfg.PasswordMinLength); err != nil {
		return apperror.Invalid(err.Error())
	}
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		return apperror.NotFound("user not found")
	}
	if !VerifyPassword(oldPassword, user.PasswordHash) {
		return apperror.Invalid("current password is incorrect")
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	return uow.Do(s.db, ctx, func(ctx context.Context) error {
		tx, _ := uow.Tx(ctx)
		var current model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, userID).Error; err != nil {
			return err
		}
		if current.PasswordHash != user.PasswordHash {
			return apperror.Invalid("current password is incorrect")
		}
		if err := tx.Model(&current).Updates(map[string]any{"password_hash": hash, "password_changed_at": time.Now()}).Error; err != nil {
			return err
		}
		return s.RevokeUserSessions(ctx, userID, "password_changed")
	})
}

func (s *Service) NewCaptcha(ctx context.Context) (Captcha, error) {
	return s.captchas.New(ctx)
}

func (s *Service) MFAChallengeInfo(ctx context.Context, raw string) (MFAChallengeInfo, error) {
	return s.mfa.ChallengeInfoPreview(ctx, raw)
}

func (s *Service) SetupMFAEnrollment(ctx context.Context, challengeRaw string) (MFASetup, error) {
	return s.mfa.SetupEnrollment(ctx, challengeRaw)
}

func (s *Service) ConfirmMFAEnrollment(ctx context.Context, challengeRaw, code, ip, userAgent string) (*LoginResult, error) {
	return s.mfa.ConfirmEnrollment(ctx, challengeRaw, code, ip, userAgent)
}

func (s *Service) VerifyMFA(ctx context.Context, challengeRaw, code, ip, userAgent string) (*LoginResult, error) {
	return s.mfa.VerifyTOTP(ctx, challengeRaw, code, ip, userAgent)
}

func (s *Service) VerifyMFARecovery(ctx context.Context, challengeRaw, recoveryCode, ip, userAgent string) (*LoginResult, error) {
	return s.mfa.VerifyRecovery(ctx, challengeRaw, recoveryCode, ip, userAgent)
}

func (s *Service) SetupMFAForUser(ctx context.Context, userID int64) (MFASetup, error) {
	return s.mfa.SetupForUser(ctx, userID)
}

func (s *Service) ConfirmMFAForUser(ctx context.Context, userID int64, code string) ([]string, error) {
	return s.mfa.ConfirmForUser(ctx, userID, code)
}

func (s *Service) DisableMFAForUser(ctx context.Context, userID int64, password string) error {
	return s.mfa.DisableForUser(ctx, userID, password)
}

func (s *Service) ResetMFA(ctx context.Context, userID int64) error {
	return s.mfa.Reset(ctx, userID)
}

func (s *Service) SecurityInfo(ctx context.Context, userID int64) (SecurityInfo, error) {
	return s.mfa.Security(ctx, userID)
}

func (s *Service) SwitchTenant(ctx context.Context, userID, currentSessionID, targetTenantID int64, ip, userAgent, deviceName string) (*LoginResult, error) {
	return s.platform.SwitchTenant(ctx, userID, currentSessionID, targetTenantID, ip, userAgent, deviceName)
}

// UnlinkIdentity removes one external identity mapping. It works whether or not
// OIDC provider discovery is enabled.
func (s *Service) UnlinkIdentity(ctx context.Context, userID int64, provider string) error {
	return s.identities.Unlink(ctx, userID, provider)
}

// IdentityProviderNames lists the providers linked to a user.
func (s *Service) IdentityProviderNames(ctx context.Context, userID int64) ([]string, error) {
	return s.identities.Names(ctx, userID)
}

// NewOIDCService builds the OIDC sub-service, returning nil when disabled.
func NewOIDCService(ctx context.Context, db *gorm.DB, redisClient *redis.Client, cfg config.OIDCConfig, authService *Service, logger *slog.Logger) (*OIDCService, error) {
	return oidc.NewService(ctx, db, redisClient, cfg, authService.tokens, authService.identities, authService, logger)
}

// OIDCErrorRedirect sends the browser back to the login screen with a reason.
func OIDCErrorRedirect(w http.ResponseWriter, r *http.Request, frontendURL, reason string) {
	oidc.ErrorRedirect(w, r, frontendURL, reason)
}

func (s *Service) createMFAChallenge(ctx context.Context, user model.User, kind string) (string, error) {
	return s.mfa.CreateChallenge(ctx, user, kind)
}

func (s *Service) mfaKey(userID int64) string { return s.mfa.FailureKey(userID) }
