package mfa

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth/session"
	"keel/server/internal/platform/auth/token"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
)

// Service owns the TOTP factor, recovery codes and the MFA challenge store.
type Service struct {
	db        *gorm.DB
	redis     *redis.Client
	cfg       *config.AuthConfig
	tokens    *token.Manager
	sessions  SessionIssuer
	revoker   SessionRevoker
	roles     RoleResolver
	audit     LoginAuditor
	failures  LoginCounter
	verifyPwd VerifyPasswordFunc
}

// Deps are the collaborators the MFA service needs from the facade.
type Deps struct {
	DB             *gorm.DB
	Redis          *redis.Client
	Config         *config.AuthConfig
	Tokens         *token.Manager
	Sessions       SessionIssuer
	Revoker        SessionRevoker
	Roles          RoleResolver
	Audit          LoginAuditor
	Failures       LoginCounter
	VerifyPassword VerifyPasswordFunc
}

func NewService(deps Deps) *Service {
	return &Service{
		db: deps.DB, redis: deps.Redis, cfg: deps.Config, tokens: deps.Tokens,
		sessions: deps.Sessions, revoker: deps.Revoker, roles: deps.Roles,
		audit: deps.Audit, failures: deps.Failures, verifyPwd: deps.VerifyPassword,
	}
}

// Requirement reports whether the user must pass or enroll MFA.
func (s *Service) Requirement(ctx context.Context, user model.User, roles []string) (bool, string, error) {
	if !s.cfg.MFA.Enabled {
		return false, "", nil
	}
	var factorCount int64
	if err := s.db.WithContext(ctx).Model(&model.AuthFactor{}).
		Where("tenant_id = ? AND user_id = ? AND type = 'totp' AND status = 'active'", user.TenantID, user.ID).
		Count(&factorCount).Error; err != nil {
		return false, "", err
	}
	if factorCount > 0 {
		return true, MFAChallengeVerify, nil
	}
	if s.cfg.MFA.RequireSuper && session.IsSuper(roles) {
		return true, MFAChallengeEnroll, nil
	}
	return false, "", nil
}

// CreateChallenge stores a pending challenge and returns its raw token.
func (s *Service) CreateChallenge(ctx context.Context, user model.User, kind string) (string, error) {
	raw, err := s.tokens.NewToken()
	if err != nil {
		return "", err
	}
	// 调用方快照可能滞后于安全版本变更（如刚启用 MFA、改密），按主键重读最新版本，
	// 否则版本校验会把刚签发的 challenge 判为无效。
	var current model.User
	if err := s.db.WithContext(ctx).Select("id", "tenant_id", "security_version").First(&current, user.ID).Error; err != nil {
		return "", err
	}
	payload, _ := json.Marshal(Challenge{
		UserID: current.ID, TenantID: current.TenantID, UserSV: current.SecurityVersion, Kind: kind,
		ExpiresAt: time.Now().Add(s.cfg.MFA.ChallengeTTL.Duration),
	})
	key := "auth:mfa:challenge:" + s.tokens.Hash(raw)
	if err := s.redis.Set(ctx, key, payload, s.cfg.MFA.ChallengeTTL.Duration).Err(); err != nil {
		return "", err
	}
	return raw, nil
}

func (s *Service) consumeChallenge(ctx context.Context, raw, kind string) (Challenge, error) {
	challenge, err := s.challengeWithoutConsuming(ctx, raw)
	if err != nil {
		return Challenge{}, err
	}
	if err := requireChallengeKind(challenge, kind); err != nil {
		return Challenge{}, err
	}
	// Challenge payloads are immutable. Only one matching request can delete this key.
	if err := s.redis.GetDel(ctx, "auth:mfa:challenge:"+s.tokens.Hash(raw)).Err(); err != nil {
		if err == redis.Nil {
			return Challenge{}, ErrChallengeInvalid
		}
		return Challenge{}, err
	}
	return challenge, nil
}

func requireChallengeKind(challenge Challenge, kind string) error {
	if challenge.Kind == kind {
		return nil
	}
	if kind == MFAChallengeEnroll {
		return apperror.Conflict("this challenge is not for MFA enrollment")
	}
	return apperror.Conflict("this challenge is not for MFA verification")
}

func (s *Service) challengeWithoutConsuming(ctx context.Context, raw string) (Challenge, error) {
	if raw == "" {
		return Challenge{}, ErrChallengeInvalid
	}
	data, err := s.redis.Get(ctx, "auth:mfa:challenge:"+s.tokens.Hash(raw)).Bytes()
	if err != nil {
		if err == redis.Nil {
			return Challenge{}, ErrChallengeInvalid
		}
		return Challenge{}, err
	}
	var challenge Challenge
	if err := json.Unmarshal(data, &challenge); err != nil || time.Now().After(challenge.ExpiresAt) {
		return Challenge{}, ErrChallengeInvalid
	}
	return challenge, nil
}

// ChallengeInfoPreview describes a pending challenge without consuming it.
func (s *Service) ChallengeInfoPreview(ctx context.Context, raw string) (ChallengeInfo, error) {
	challenge, err := s.challengeWithoutConsuming(ctx, raw)
	if err != nil {
		return ChallengeInfo{}, err
	}
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", challenge.UserID, challenge.TenantID).First(&user).Error; err != nil {
		return ChallengeInfo{}, ErrChallengeInvalid
	}
	if user.SecurityVersion != challenge.UserSV {
		return ChallengeInfo{}, ErrChallengeInvalid
	}
	return ChallengeInfo{Username: user.Username, Kind: challenge.Kind, ExpiresAt: challenge.ExpiresAt}, nil
}

// SetupEnrollment prepares (or re-prepares) the TOTP secret for an enrollment
// challenge without consuming it.
func (s *Service) SetupEnrollment(ctx context.Context, challengeRaw string) (Setup, error) {
	challenge, err := s.challengeWithoutConsuming(ctx, challengeRaw)
	if err != nil {
		return Setup{}, err
	}
	if err := requireChallengeKind(challenge, MFAChallengeEnroll); err != nil {
		return Setup{}, err
	}
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", challenge.UserID, challenge.TenantID).First(&user).Error; err != nil {
		return Setup{}, ErrChallengeInvalid
	}
	if user.SecurityVersion != challenge.UserSV {
		return Setup{}, ErrChallengeInvalid
	}
	return s.prepareFactor(ctx, user)
}

// ConfirmEnrollment activates the pending factor and issues a session.
func (s *Service) ConfirmEnrollment(ctx context.Context, challengeRaw, code, ip, userAgent string) (*session.LoginResult, error) {
	challenge, err := s.consumeChallenge(ctx, challengeRaw, MFAChallengeEnroll)
	if err != nil {
		return nil, err
	}
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", challenge.UserID, challenge.TenantID).First(&user).Error; err != nil {
		return nil, ErrChallengeInvalid
	}
	if user.SecurityVersion != challenge.UserSV {
		return nil, ErrChallengeInvalid
	}
	if user.Status != "enabled" {
		return nil, session.ErrAccountDisabled
	}
	if s.Throttled(ctx, user.ID) {
		return nil, ErrRateLimited
	}
	recoveryCodes, err := s.confirmFactor(ctx, user, code)
	if err != nil {
		s.recordFailure(ctx, user.ID)
		s.failures.RecordFailure(ctx, ip, user.Username)
		s.audit.WriteLoginLog(ctx, user.TenantID, user.Username, false, "mfa_enrollment_failed", ip, userAgent, nil)
		return nil, err
	}
	s.clearFailures(ctx, user.ID)
	user.SecurityVersion++ // confirmFactor advances this version in its transaction.
	result, err := s.sessions.IssueAfterMFA(ctx, user, ip, userAgent, "mfa_enrolled")
	if err != nil {
		return nil, err
	}
	result.RecoveryCodes = recoveryCodes
	return result, nil
}

// VerifyTOTP validates a TOTP code for a verify challenge and issues a session.
func (s *Service) VerifyTOTP(ctx context.Context, challengeRaw, code, ip, userAgent string) (*session.LoginResult, error) {
	challenge, err := s.consumeChallenge(ctx, challengeRaw, MFAChallengeVerify)
	if err != nil {
		return nil, err
	}
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", challenge.UserID, challenge.TenantID).First(&user).Error; err != nil {
		return nil, ErrChallengeInvalid
	}
	if user.SecurityVersion != challenge.UserSV {
		return nil, ErrChallengeInvalid
	}
	if user.Status != "enabled" {
		return nil, session.ErrAccountDisabled
	}
	if s.Throttled(ctx, user.ID) {
		return nil, ErrRateLimited
	}
	var factor model.AuthFactor
	if err := s.db.WithContext(ctx).Where("tenant_id = ? AND user_id = ? AND type = 'totp' AND status = 'active'", user.TenantID, user.ID).First(&factor).Error; err != nil {
		return nil, ErrChallengeInvalid
	}
	secret, err := decryptSecret(s.cfg.MFA.EncryptionKey, factor.SecretEncrypted)
	if err != nil || !totp.Validate(strings.TrimSpace(code), secret) {
		s.recordFailure(ctx, user.ID)
		s.failures.RecordFailure(ctx, ip, user.Username)
		s.audit.WriteLoginLog(ctx, user.TenantID, user.Username, false, "mfa_invalid_code", ip, userAgent, nil)
		return nil, ErrCodeInvalid
	}
	s.clearFailures(ctx, user.ID)
	now := time.Now()
	_ = s.db.WithContext(ctx).Model(&model.AuthFactor{}).Where("id = ?", factor.ID).Updates(map[string]any{"last_used_at": now}).Error
	return s.sessions.IssueAfterMFA(ctx, user, ip, userAgent, "mfa")
}

// VerifyRecovery burns one recovery code and issues a session.
func (s *Service) VerifyRecovery(ctx context.Context, challengeRaw, recoveryCode, ip, userAgent string) (*session.LoginResult, error) {
	challenge, err := s.consumeChallenge(ctx, challengeRaw, MFAChallengeVerify)
	if err != nil {
		return nil, err
	}
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", challenge.UserID, challenge.TenantID).First(&user).Error; err != nil {
		return nil, ErrChallengeInvalid
	}
	if user.SecurityVersion != challenge.UserSV {
		return nil, ErrChallengeInvalid
	}
	if user.Status != "enabled" {
		return nil, session.ErrAccountDisabled
	}
	if s.Throttled(ctx, user.ID) {
		return nil, ErrRateLimited
	}
	normalized := normalizeRecoveryCode(recoveryCode)
	if normalized == "" {
		return nil, ErrCodeInvalid
	}
	now := time.Now()
	result := s.db.WithContext(ctx).Model(&model.AuthRecoveryCode{}).
		Where("tenant_id = ? AND user_id = ? AND code_hash = ? AND used_at IS NULL", user.TenantID, user.ID, s.tokens.Hash("recovery:"+normalized)).
		Update("used_at", now)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		s.recordFailure(ctx, user.ID)
		s.failures.RecordFailure(ctx, ip, user.Username)
		s.audit.WriteLoginLog(ctx, user.TenantID, user.Username, false, "mfa_recovery_invalid", ip, userAgent, nil)
		return nil, ErrCodeInvalid
	}
	s.clearFailures(ctx, user.ID)
	return s.sessions.IssueAfterMFA(ctx, user, ip, userAgent, "mfa_recovery")
}

// SetupForUser prepares enrollment for an already authenticated user.
func (s *Service) SetupForUser(ctx context.Context, userID int64) (Setup, error) {
	ctx = database.WithControl(ctx)
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		return Setup{}, apperror.NotFound("user not found")
	}
	return s.prepareFactor(ctx, user)
}

// ConfirmForUser activates the pending factor and revokes existing sessions.
func (s *Service) ConfirmForUser(ctx context.Context, userID int64, code string) ([]string, error) {
	ctx = database.WithControl(ctx)
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		return nil, apperror.NotFound("user not found")
	}
	return s.confirmFactor(ctx, user, code)
}

// DisableForUser removes the factor after a password re-check.
func (s *Service) DisableForUser(ctx context.Context, userID int64, password string) error {
	ctx = database.WithControl(ctx)
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		return apperror.NotFound("user not found")
	}
	if !s.verifyPwd(password, user.PasswordHash) {
		return apperror.Invalid("password is incorrect")
	}
	return s.deleteFactors(ctx, user.ID, "mfa_disabled", &user)
}

// Reset removes the factor without a password, used by administrators.
func (s *Service) Reset(ctx context.Context, userID int64) error {
	return s.deleteFactors(ctx, userID, "mfa_reset", nil)
}

// Security reports the account security snapshot.
func (s *Service) Security(ctx context.Context, userID int64) (SecurityInfo, error) {
	ctx = database.WithControl(ctx)
	info := SecurityInfo{Identities: []IdentityView{}}
	var user model.User
	if err := s.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		return info, apperror.NotFound("user not found")
	}
	var factor model.AuthFactor
	err := s.db.WithContext(ctx).Where("tenant_id = ? AND user_id = ? AND type = 'totp' AND status = 'active'", user.TenantID, userID).First(&factor).Error
	if err == nil {
		info.MFAEnabled = true
		info.Factor = &FactorView{Type: factor.Type, ConfirmedAt: factor.ConfirmedAt, LastUsedAt: factor.LastUsedAt}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return info, err
	}
	roles, err := s.roles.RoleCodes(ctx, user)
	if err != nil {
		return info, err
	}
	required, _, err := s.Requirement(ctx, user, roles)
	if err != nil {
		return info, err
	}
	info.MFARequired = required
	if info.MFAEnabled {
		_ = s.db.WithContext(ctx).Model(&model.AuthRecoveryCode{}).
			Where("tenant_id = ? AND user_id = ? AND used_at IS NULL", user.TenantID, userID).Count(&info.RecoveryCodesRemaining).Error
	}
	var identities []model.AuthIdentity
	if err := s.db.WithContext(ctx).Where("tenant_id = ? AND user_id = ?", user.TenantID, userID).Order("provider").Find(&identities).Error; err != nil {
		return info, err
	}
	for _, identity := range identities {
		info.Identities = append(info.Identities, IdentityView{Provider: identity.Provider, Email: identity.Email, CreatedAt: identity.CreatedAt})
	}
	return info, nil
}

func (s *Service) prepareFactor(ctx context.Context, user model.User) (Setup, error) {
	var setup Setup
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Confirm and reset take the same lock before changing the factor.
		var current model.User
		if err := tx.Select("id", "security_version", "status").Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, user.ID).Error; err != nil {
			return err
		}
		if current.SecurityVersion != user.SecurityVersion || current.Status != "enabled" {
			return ErrChallengeInvalid
		}
		var err error
		setup, err = s.writePendingFactor(tx, user)
		return err
	})
	if err != nil {
		return Setup{}, err
	}
	return setup, nil
}

func (s *Service) writePendingFactor(tx *gorm.DB, user model.User) (Setup, error) {
	var existing model.AuthFactor
	err := tx.Where("tenant_id = ? AND user_id = ? AND type = 'totp'", user.TenantID, user.ID).First(&existing).Error
	if err == nil && existing.Status == "active" {
		return Setup{}, ErrAlreadyEnabled
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return Setup{}, err
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: s.cfg.MFA.Issuer, AccountName: user.Username})
	if err != nil {
		return Setup{}, err
	}
	encrypted, err := encryptSecret(s.cfg.MFA.EncryptionKey, key.Secret())
	if err != nil {
		return Setup{}, err
	}
	if existing.ID == 0 {
		existing = model.AuthFactor{
			TenantID: user.TenantID, UserID: user.ID, Type: "totp",
			SecretEncrypted: encrypted, Status: "pending",
		}
		if err := tx.Create(&existing).Error; err != nil {
			return Setup{}, err
		}
	} else {
		if err := tx.Model(&existing).Updates(map[string]any{
			"secret_encrypted": encrypted, "status": "pending", "confirmed_at": nil,
		}).Error; err != nil {
			return Setup{}, err
		}
	}
	return Setup{Secret: key.Secret(), OTPAuthURL: key.URL()}, nil
}

func (s *Service) confirmFactor(ctx context.Context, user model.User, code string) ([]string, error) {
	var codes []string
	err := uow.Do(s.db, ctx, func(ctx context.Context) error {
		tx, _ := uow.Tx(ctx)
		var current model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, user.ID).Error; err != nil {
			return err
		}
		if current.SecurityVersion != user.SecurityVersion || current.Status != "enabled" {
			return ErrChallengeInvalid
		}
		var factor model.AuthFactor
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("tenant_id = ? AND user_id = ? AND type = 'totp' AND status = 'pending'", user.TenantID, user.ID).First(&factor).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrNotEnabled
		}
		if err != nil {
			return err
		}
		secret, err := decryptSecret(s.cfg.MFA.EncryptionKey, factor.SecretEncrypted)
		if err != nil {
			return err
		}
		if !totp.Validate(strings.TrimSpace(code), secret) {
			return ErrCodeInvalid
		}
		if err := tx.Model(&factor).Updates(map[string]any{"status": "active", "confirmed_at": time.Now()}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", user.ID).Delete(&model.AuthRecoveryCode{}).Error; err != nil {
			return err
		}
		for i := 0; i < s.cfg.MFA.RecoveryCodes; i++ {
			code, err := generateRecoveryCode()
			if err != nil {
				return err
			}
			record := model.AuthRecoveryCode{TenantID: user.TenantID, UserID: user.ID, CodeHash: s.tokens.Hash("recovery:" + normalizeRecoveryCode(code))}
			if err := tx.Create(&record).Error; err != nil {
				return err
			}
			codes = append(codes, code)
		}
		_, err = s.revoker.RevokeUserSessions(ctx, user.ID, "mfa_enabled")
		return err
	})
	if err != nil {
		if errors.Is(err, ErrCodeInvalid) || errors.Is(err, ErrNotEnabled) || errors.Is(err, ErrChallengeInvalid) {
			return nil, err
		}
		return nil, apperror.Wrap(apperror.CodeMFAConfirmFailed, 500, "mfa_confirm_failed", err)
	}
	return codes, nil
}

func (s *Service) deleteFactors(ctx context.Context, userID int64, reason string, verified *model.User) error {
	return uow.Do(s.db, ctx, func(ctx context.Context) error {
		tx, _ := uow.Tx(ctx)
		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error; err != nil {
			return err
		}
		if verified != nil && verified.PasswordHash != user.PasswordHash {
			return apperror.Invalid("password is incorrect")
		}
		if err := tx.Where("user_id = ?", userID).Delete(&model.AuthFactor{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", userID).Delete(&model.AuthRecoveryCode{}).Error; err != nil {
			return err
		}
		_, err := s.revoker.RevokeUserSessions(ctx, userID, reason)
		return err
	})
}

// FailureKey is the Redis key holding the per-account failure counter.
func (s *Service) FailureKey(userID int64) string {
	return "auth:mfa:fail:" + strconv.FormatInt(userID, 10)
}

// Throttled reports whether the account exceeded its failed-attempt budget.
func (s *Service) Throttled(ctx context.Context, userID int64) bool {
	count, err := s.redis.Get(ctx, s.FailureKey(userID)).Int64()
	return err == nil && count >= MaxFailures
}

func (s *Service) recordFailure(ctx context.Context, userID int64) {
	key := s.FailureKey(userID)
	pipe := s.redis.Pipeline()
	pipe.Incr(ctx, key)
	pipe.Expire(ctx, key, FailureWindow)
	_, _ = pipe.Exec(ctx)
}

func (s *Service) clearFailures(ctx context.Context, userID int64) {
	_ = s.redis.Del(ctx, s.FailureKey(userID)).Err()
}

func encryptSecret(key, value string) (string, error) {
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(value), nil)
	return "v1:" + base64.RawStdEncoding.EncodeToString(sealed), nil
}

func decryptSecret(key, value string) (string, error) {
	if !strings.HasPrefix(value, "v1:") {
		return "", errors.New("unsupported MFA secret format")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(value, "v1:"))
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("invalid MFA secret")
	}
	plain, err := gcm.Open(nil, raw[:gcm.NonceSize()], raw[gcm.NonceSize():], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func generateRecoveryCode() (string, error) {
	raw := make([]byte, 10)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	encoded := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
	return encoded[0:4] + "-" + encoded[4:8] + "-" + encoded[8:12] + "-" + encoded[12:16], nil
}

func normalizeRecoveryCode(code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	code = strings.ReplaceAll(code, "-", "")
	code = strings.ReplaceAll(code, " ", "")
	return code
}
