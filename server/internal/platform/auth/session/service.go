package session

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth/token"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/observability"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/contextx"
)

// PlatformProfiles assembles the platform administrator profile. The platform
// package implements it and the auth facade wires it, so this package carries
// no platform control-plane SQL.
type PlatformProfiles interface {
	PlatformProfile(ctx context.Context, userID, tenantID int64) (Profile, error)
	PlatformProfileWithDB(ctx context.Context, db *gorm.DB, userID, tenantID int64) (Profile, error)
}

// Service owns session lifecycle, access token caching, refresh rotation and
// profile assembly.
type Service struct {
	db       *gorm.DB
	redis    *redis.Client
	cfg      *config.AuthConfig
	features config.Features
	tokens   *token.Manager
	metrics  *observability.Metrics
	logger   *slog.Logger
	platform PlatformProfiles
}

func New(db *gorm.DB, redisClient *redis.Client, cfg *config.AuthConfig, features config.Features, tokens *token.Manager, metrics *observability.Metrics, logger *slog.Logger) *Service {
	return &Service{
		db: db, redis: redisClient, cfg: cfg, features: features,
		tokens: tokens, metrics: metrics, logger: logger,
	}
}

// UsePlatformProfiles wires the platform profile resolver after construction,
// because the platform service itself needs this service to mint sessions.
func (s *Service) UsePlatformProfiles(profiles PlatformProfiles) { s.platform = profiles }

// IssueOptions describes one session to mint for an authenticated user.
type IssueOptions struct {
	// User is the session owner and supplies the token display names.
	User model.User
	// TenantID overrides the session tenant when it differs from User.TenantID.
	TenantID int64
	// Platform marks a read-only platform control-plane session.
	Platform bool
	// ProfileAfter defers profile assembly until the session and its refresh
	// token exist, which is the ordering platform tenant switching relies on.
	ProfileAfter func(ctx context.Context) (Profile, error)
	// Method is the login log reason code.
	Method     string
	IP         string
	UserAgent  string
	DeviceName string
}

func (s *Service) Issue(ctx context.Context, opts IssueOptions) (*LoginResult, error) {
	if _, nested := uow.Tx(ctx); nested {
		return nil, errors.New("session issuance requires its own commit")
	}
	deviceName := opts.DeviceName
	if deviceName == "" {
		deviceName = SummarizeAgent(opts.UserAgent)
	}
	tenantID := opts.TenantID
	if tenantID == 0 {
		tenantID = opts.User.TenantID
	}
	ctx = database.WithControl(ctx)
	now := time.Now()
	sess := model.AuthSession{
		TenantID: tenantID, UserID: opts.User.ID, PlatformSession: opts.Platform,
		DeviceName: Truncate(deviceName, 120), IP: Truncate(opts.IP, 64),
		UserAgent: Truncate(opts.UserAgent, 512), LastSeenAt: now,
		AbsoluteExpiresAt: now.Add(s.cfg.SessionAbsoluteTTL.Duration), AccessPendingAt: &now,
	}
	var result *LoginResult
	var publishErr error
	err := uow.Do(s.db, ctx, func(txCtx context.Context) error {
		tx, _ := uow.Tx(txCtx)
		var tenant model.Tenant
		if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).
			Where("id = ? AND status = 'enabled' AND (expires_at IS NULL OR expires_at > now())", tenantID).First(&tenant).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrSessionRevoked
			}
			return err
		}
		var user model.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, sess.UserID).Error; err != nil {
			return err
		}
		if user.Status != "enabled" {
			return ErrAccountDisabled
		}
		if user.SecurityVersion != opts.User.SecurityVersion {
			return ErrSessionRevoked
		}
		sess.UserSV, sess.TenantSV = user.SecurityVersion, tenant.SecurityVersion
		if err := s.enforceSessionLimit(txCtx, sess, s.cfg.MaxSessionsPerUser-1); err != nil {
			return err
		}
		if err := tx.Create(&sess).Error; err != nil {
			return err
		}
		refreshRaw, record, err := s.createRefreshToken(sess, 1, now)
		if err != nil {
			return err
		}
		if err := tx.Create(record).Error; err != nil {
			return err
		}
		var profile Profile
		if opts.ProfileAfter != nil {
			profile, err = opts.ProfileAfter(txCtx)
		} else {
			profile, _, err = s.LoadProfileWithDB(txCtx, tx, user)
		}
		if err != nil {
			return err
		}
		access, err := s.newAccessToken(sess, profile, profile.Roles, opts.Platform || IsSuper(profile.Roles))
		if err != nil {
			return err
		}
		result = &LoginResult{AccessToken: access.raw, AccessExpiresAt: access.info.ExpiresAt, RefreshToken: refreshRaw, Profile: profile}
		uow.AfterCommit(txCtx, func() {
			published, err := s.publish(ctx, access)
			if err != nil {
				publishErr = s.compensatePublication(ctx, sess.ID, err)
			} else if !published {
				publishErr = ErrSessionRevoked
			}
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if publishErr != nil {
		return nil, publishErr
	}
	s.WriteLoginLog(ctx, tenantID, result.Profile.User.Username, true, opts.Method, opts.IP, opts.UserAgent, &sess.ID)
	return result, nil
}

// IssueAfterMFA loads a fresh profile and then mints the session.
func (s *Service) IssueAfterMFA(ctx context.Context, user model.User, ip, userAgent, method string) (*LoginResult, error) {
	return s.Issue(ctx, IssueOptions{
		User: user, Method: method, IP: ip, UserAgent: userAgent,
	})
}

func (s *Service) Refresh(ctx context.Context, refreshRaw, ip, userAgent string) (*LoginResult, error) {
	if refreshRaw == "" {
		return nil, ErrRefreshInvalid
	}
	if _, nested := uow.Tx(ctx); nested {
		return nil, errors.New("session refresh requires its own commit")
	}
	ctx = database.WithControl(ctx)
	hash := s.tokens.Hash(refreshRaw)
	var result *LoginResult
	var postErr error
	err := uow.Do(s.db, ctx, func(txCtx context.Context) error {
		tx, _ := uow.Tx(txCtx)
		var refresh model.AuthRefreshToken
		if err := tx.Select("session_id").Where("token_hash = ?", hash).First(&refresh).Error; err != nil {
			return ErrRefreshInvalid
		}
		var sess model.AuthSession
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&sess, refresh.SessionID).Error; err != nil {
			return ErrRefreshInvalid
		}
		if err := tx.Where("token_hash = ?", hash).First(&refresh).Error; err != nil {
			return ErrRefreshInvalid
		}
		now := time.Now()
		revoke := func(reason string, terminal error) error {
			postErr = terminal
			return s.revokeOne(txCtx, ctx, &sess, reason, now)
		}
		if sess.RevokedAt != nil {
			return ErrRefreshInvalid
		}
		if refresh.UsedAt != nil || refresh.RevokedAt != nil {
			return revoke("refresh_token_replay", ErrRefreshReplay)
		}
		if !refresh.ExpiresAt.After(now) || !sess.AbsoluteExpiresAt.After(now) {
			return ErrRefreshInvalid
		}
		var tenant model.Tenant
		err := tx.Where("status = 'enabled' AND (expires_at IS NULL OR expires_at > now())").First(&tenant, sess.TenantID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && tenant.SecurityVersion != sess.TenantSV {
			return revoke("tenant_unavailable", ErrSessionRevoked)
		}
		if err != nil {
			return err
		}
		var user model.User
		err = tx.First(&user, sess.UserID).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || err == nil && (user.Status != "enabled" || user.SecurityVersion != sess.UserSV) {
			return revoke("account_unavailable", ErrSessionRevoked)
		}
		if err != nil {
			return err
		}
		var profile Profile
		if sess.PlatformSession {
			profile, err = s.platform.PlatformProfileWithDB(txCtx, tx, sess.UserID, sess.TenantID)
			if errors.Is(err, ErrAccountDisabled) || apperror.As(err).Code == apperror.CodeForbidden {
				return revoke("platform_permission_revoked", ErrSessionRevoked)
			}
		} else {
			profile, _, err = s.LoadProfileWithDB(txCtx, tx, user)
		}
		if err != nil {
			return err
		}
		newRaw, record, err := s.createRefreshToken(sess, refresh.Generation+1, now)
		if err != nil {
			return err
		}
		if err := tx.Create(record).Error; err != nil {
			return err
		}
		if err := tx.Model(&refresh).Updates(map[string]any{"used_at": now, "replaced_by_id": record.ID}).Error; err != nil {
			return err
		}
		if err := tx.Model(&sess).Updates(map[string]any{"last_seen_at": now, "access_pending_at": now}).Error; err != nil {
			return err
		}
		access, err := s.newAccessToken(sess, profile, profile.Roles, sess.PlatformSession || IsSuper(profile.Roles))
		if err != nil {
			return err
		}
		result = &LoginResult{AccessToken: access.raw, AccessExpiresAt: access.info.ExpiresAt, RefreshToken: newRaw, Profile: profile}
		uow.AfterCommit(txCtx, func() {
			// A concurrent replay can revoke the session before this hook runs.
			// Lua then skips publication and the winning rotation is already revoked.
			if _, err := s.publish(ctx, access); err != nil {
				postErr = s.compensatePublication(ctx, sess.ID, err)
			}
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	if postErr != nil {
		if errors.Is(postErr, ErrRefreshReplay) && s.metrics != nil {
			s.metrics.TokenReplayed()
		}
		return nil, postErr
	}
	return result, nil
}

// Sessions lists live sessions for the account UI.
func (s *Service) Sessions(ctx context.Context, userID, currentSessionID int64) ([]SessionView, error) {
	var sessions []model.AuthSession
	if err := s.db.WithContext(ctx).Where("user_id = ? AND revoked_at IS NULL AND absolute_expires_at > now()", userID).Order("last_seen_at DESC").Find(&sessions).Error; err != nil {
		return nil, err
	}
	result := make([]SessionView, 0, len(sessions))
	for _, sess := range sessions {
		result = append(result, SessionView{
			ID: sess.ID, DeviceName: sess.DeviceName, IP: sess.IP, UserAgent: sess.UserAgent,
			LastSeenAt: sess.LastSeenAt, ExpiresAt: sess.AbsoluteExpiresAt, Current: sess.ID == currentSessionID,
		})
	}
	return result, nil
}

// Profile returns the caller's profile, honouring platform sessions.
func (s *Service) Profile(ctx context.Context, userID, tenantID int64, platformSession bool) (Profile, error) {
	if platformSession {
		return s.platform.PlatformProfile(ctx, userID, tenantID)
	}
	var user model.User
	if tenantID == 0 {
		tenantID = DefaultTenantID
	}
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", userID, tenantID).First(&user).Error; err != nil {
		return Profile{}, apperror.NotFound("user not found")
	}
	profile, _, err := s.LoadProfile(ctx, user)
	return profile, err
}

func (s *Service) createRefreshToken(sess model.AuthSession, generation int, now time.Time) (string, *model.AuthRefreshToken, error) {
	raw, err := s.tokens.NewToken()
	if err != nil {
		return "", nil, err
	}
	expires := now.Add(s.cfg.RefreshTTL.Duration)
	if expires.After(sess.AbsoluteExpiresAt) {
		expires = sess.AbsoluteExpiresAt
	}
	return raw, &model.AuthRefreshToken{
		TenantID: sess.TenantID, SessionID: sess.ID, TokenHash: s.tokens.Hash(raw),
		Generation: generation, ExpiresAt: expires,
	}, nil
}

// LoadProfile resolves roles, permissions and menus for a user.
func (s *Service) LoadProfile(ctx context.Context, user model.User) (Profile, []int64, error) {
	return s.LoadProfileWithDB(ctx, s.db.WithContext(ctx), user)
}

// LoadProfileWithDB resolves a profile through an explicit transaction handle.
func (s *Service) LoadProfileWithDB(ctx context.Context, db *gorm.DB, user model.User) (Profile, []int64, error) {
	var roles []model.Role
	if err := db.WithContext(ctx).
		Joins("JOIN sys_user_roles ur ON ur.role_id = sys_roles.id AND ur.user_id = ? AND ur.tenant_id = sys_roles.tenant_id", user.ID).
		Where("sys_roles.status = 'enabled' AND sys_roles.deleted_at IS NULL").
		Find(&roles).Error; err != nil {
		return Profile{}, nil, err
	}
	roleIDs := make([]int64, 0, len(roles))
	roleCodeList := make([]string, 0, len(roles))
	for _, role := range roles {
		roleIDs = append(roleIDs, role.ID)
		roleCodeList = append(roleCodeList, role.Code)
	}
	super := IsSuper(roleCodeList)
	var menus []model.Menu
	query := db.WithContext(ctx).Where("sys_menus.tenant_id = ? AND sys_menus.status = 'enabled' AND sys_menus.deleted_at IS NULL", user.TenantID)
	if !super {
		if len(roleIDs) == 0 {
			return ProfileFrom(user, roleCodeList, nil, s.features), roleIDs, nil
		}
		query = query.Joins("JOIN sys_role_menus rm ON rm.menu_id = sys_menus.id AND rm.tenant_id = sys_menus.tenant_id").
			Where("rm.role_id IN ?", roleIDs).Distinct("sys_menus.*")
	}
	if err := query.Order("sys_menus.sort ASC, sys_menus.id ASC").Find(&menus).Error; err != nil {
		return Profile{}, nil, err
	}
	return ProfileFrom(user, roleCodeList, menus, s.features), roleIDs, nil
}

// RoleCodes returns the enabled role codes of a user.
func (s *Service) RoleCodes(ctx context.Context, user model.User) ([]string, error) {
	profile, _, err := s.LoadProfile(ctx, user)
	if err != nil {
		return nil, err
	}
	return profile.Roles, nil
}

// WriteLoginLog appends one login audit row.
func (s *Service) WriteLoginLog(ctx context.Context, tenantID int64, username string, success bool, reason, ip, ua string, sessionID *int64) {
	result := "failed"
	if success {
		result = "succeeded"
	}
	if reason == "" {
		reason = "unknown"
	}
	db := s.db.WithContext(database.WithControl(ctx))
	var user model.User
	if tenantID != 0 {
		err := db.Select("id").Where("tenant_id = ? AND username = ?", tenantID, username).Take(&user).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			s.logger.Warn("resolve login log user", "error", err)
		}
	}
	log := model.SysLog{
		Type: "login", TenantID: tenantID, UserID: user.ID, Username: Truncate(username, 64),
		Success: &success, Result: result, ReasonCode: reason, RequestID: contextx.RequestID(ctx),
		UserAgent: Truncate(ua, 512), SessionID: sessionID,
	}
	if err := db.Create(&log).Error; err != nil {
		s.logger.Warn("write login log", "error", err)
	}
}
