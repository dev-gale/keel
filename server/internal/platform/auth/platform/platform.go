// Package platform implements platform super-administrator tenant switching and
// the platform session profile.
package platform

import (
	"context"
	"errors"
	"sort"

	"gorm.io/gorm"

	"keel/server/internal/config"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth/session"
	"keel/server/internal/platform/database"
	"keel/server/internal/platform/uow"
	"keel/server/internal/shared/apperror"
)

// SessionIssuer is the slice of the session service tenant switching needs.
type SessionIssuer interface {
	Logout(ctx context.Context, sessionID int64, reason string) error
	Issue(ctx context.Context, opts session.IssueOptions) (*session.LoginResult, error)
}

// Service owns platform control-plane identity operations.
type Service struct {
	db       *gorm.DB
	features config.Features
	sessions SessionIssuer
}

func NewService(db *gorm.DB, features config.Features, sessions SessionIssuer) *Service {
	return &Service{db: db, features: features, sessions: sessions}
}

// SwitchTenant revokes the caller session and mints a read-only platform
// session bound to the target tenant.
func (s *Service) SwitchTenant(ctx context.Context, userID, currentSessionID, targetTenantID int64, ip, userAgent, deviceName string) (*session.LoginResult, error) {
	if !s.features.TenantEnabled {
		return nil, apperror.NotFound("tenant feature is disabled")
	}
	// Tenant switching is an explicit platform control-plane operation. It must
	// use the migration/control connection, not a tenant-bound RLS pool.
	ctx = database.WithControl(ctx)
	var platformUser model.User
	if err := s.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", userID, session.DefaultTenantID).First(&platformUser).Error; err != nil {
		return nil, apperror.Forbidden("platform administrator account not found")
	}
	var roles []model.Role
	if err := s.db.WithContext(ctx).Joins("JOIN sys_user_roles ur ON ur.role_id = sys_roles.id AND ur.user_id = ? AND ur.tenant_id = sys_roles.tenant_id", userID).
		Where("sys_roles.code = 'super_admin' AND sys_roles.status = 'enabled' AND sys_roles.deleted_at IS NULL").Find(&roles).Error; err != nil {
		return nil, err
	}
	if len(roles) == 0 {
		return nil, apperror.Forbidden("platform administrator permission is required")
	}
	var target model.Tenant
	if err := s.db.WithContext(ctx).Where("id = ? AND status = 'enabled' AND (expires_at IS NULL OR expires_at > now())", targetTenantID).First(&target).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, apperror.NotFound("target tenant is unavailable")
		}
		return nil, err
	}
	// Revoke the current session before creating the tenant-bound platform session.
	if err := s.sessions.Logout(ctx, currentSessionID, "tenant_switched"); err != nil {
		return nil, err
	}
	return s.sessions.Issue(ctx, session.IssueOptions{
		User: platformUser, TenantID: target.ID, Platform: true,
		ProfileAfter: func(inner context.Context) (session.Profile, error) {
			tx, _ := uow.Tx(inner)
			return s.PlatformProfileWithDB(inner, tx, platformUser.ID, target.ID)
		},
		Method: "tenant_switch", IP: ip, UserAgent: userAgent, DeviceName: deviceName,
	})
}

// PlatformProfile assembles the platform profile for a tenant-bound session.
func (s *Service) PlatformProfile(ctx context.Context, userID, tenantID int64) (session.Profile, error) {
	ctx = database.WithControl(ctx)
	var tenant model.Tenant
	if err := s.db.WithContext(ctx).Where("id = ?", tenantID).First(&tenant).Error; err != nil {
		return session.Profile{}, apperror.NotFound("target tenant not found")
	}
	return s.PlatformProfileWithDB(ctx, s.db, userID, tenantID)
}

// PlatformProfileWithDB assembles the platform profile through an explicit
// handle, so refresh rotation can reuse its transaction.
func (s *Service) PlatformProfileWithDB(ctx context.Context, db *gorm.DB, userID, tenantID int64) (session.Profile, error) {
	ctx = database.WithControl(ctx)
	var user model.User
	if err := db.WithContext(ctx).Where("id = ? AND tenant_id = ?", userID, session.DefaultTenantID).First(&user).Error; err != nil {
		return session.Profile{}, err
	}
	if user.Status != "enabled" {
		return session.Profile{}, session.ErrAccountDisabled
	}
	var roleCount int64
	if err := db.WithContext(ctx).Table("sys_user_roles ur").
		Joins("JOIN sys_roles r ON r.id = ur.role_id AND r.tenant_id = ur.tenant_id").
		Where("ur.user_id = ? AND r.code = 'super_admin' AND r.status = 'enabled' AND r.deleted_at IS NULL", userID).
		Count(&roleCount).Error; err != nil {
		return session.Profile{}, err
	}
	if roleCount == 0 {
		return session.Profile{}, apperror.Forbidden("platform administrator permission is required")
	}
	var menus []model.Menu
	if err := db.WithContext(ctx).Where("tenant_id = ? AND status = 'enabled' AND deleted_at IS NULL", tenantID).
		Order("sort ASC, id ASC").Find(&menus).Error; err != nil {
		return session.Profile{}, err
	}
	perms := make(map[string]struct{})
	nav := make([]model.Menu, 0, len(menus))
	for _, menu := range menus {
		if menu.PermCode != "" {
			perms[menu.PermCode] = struct{}{}
		}
		if menu.Type != "button" && menu.Visible {
			nav = append(nav, menu)
		}
	}
	permissions := make([]string, 0, len(perms))
	for code := range perms {
		permissions = append(permissions, code)
	}
	sort.Strings(permissions)
	return session.Profile{
		User:  session.UserView{ID: user.ID, Username: user.Username, Nickname: user.Nickname, Email: user.Email, Phone: user.Phone, Avatar: user.Avatar, Status: user.Status},
		Roles: []string{"platform_admin"}, Permissions: permissions, Menus: session.BuildMenuTree(nav),
		Features: map[string]any{"tenant": s.features.TenantEnabled},
	}, nil
}
