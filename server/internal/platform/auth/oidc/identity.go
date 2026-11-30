package oidc

import (
	"context"
	"net/http"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
	"keel/server/internal/shared/apperror"
)

// Identities owns the external identity mappings. It is always constructed,
// even when OIDC discovery is disabled, because unlinking must keep working.
type Identities struct {
	db *gorm.DB
}

func NewIdentities(db *gorm.DB) *Identities { return &Identities{db: db} }

// Unlink removes one external identity of a user.
func (i *Identities) Unlink(ctx context.Context, userID int64, provider string) error {
	ctx = database.WithControl(ctx)
	if provider == "" {
		return apperror.Invalid("provider is required")
	}
	return i.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Serialize unlinks for this account, including requests for different providers.
		var user model.User
		err := tx.Select("id", "tenant_id", "password_hash").Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, userID).Error
		if isNotFound(err) {
			return apperror.NotFound("external identity not found")
		}
		if err != nil {
			return err
		}
		result := tx.Where("tenant_id = ? AND user_id = ? AND provider = ?", user.TenantID, user.ID, provider).Delete(&model.AuthIdentity{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return apperror.NotFound("external identity not found")
		}
		if user.PasswordHash == "" {
			var remaining int64
			if err := tx.Model(&model.AuthIdentity{}).Where("tenant_id = ? AND user_id = ?", user.TenantID, user.ID).Count(&remaining).Error; err != nil {
				return err
			}
			if remaining == 0 {
				return apperror.New(apperror.CodeLastLoginMethod, http.StatusConflict, "last_login_method")
			}
		}
		return nil
	})
}

// Names lists the providers linked to a user.
func (i *Identities) Names(ctx context.Context, userID int64) ([]string, error) {
	var identities []model.AuthIdentity
	if err := i.db.WithContext(ctx).Where("user_id = ?", userID).Find(&identities).Error; err != nil {
		return nil, err
	}
	names := make([]string, 0, len(identities))
	for _, identity := range identities {
		names = append(names, identity.Provider)
	}
	return names, nil
}

// Link attaches an external subject to a local user.
func (i *Identities) Link(ctx context.Context, provider, subject string, userID int64, email string) error {
	var user model.User
	if err := i.db.WithContext(ctx).Where("id = ?", userID).First(&user).Error; err != nil {
		return apperror.NotFound("local user not found")
	}
	var existing model.AuthIdentity
	err := i.db.WithContext(ctx).Where("provider = ? AND subject = ?", provider, subject).First(&existing).Error
	if err == nil {
		if existing.UserID == userID {
			return nil
		}
		return apperror.Conflict("external identity is already linked to another user")
	}
	if !isNotFound(err) {
		return err
	}
	var current model.AuthIdentity
	err = i.db.WithContext(ctx).Where("tenant_id = ? AND user_id = ? AND provider = ?", user.TenantID, userID, provider).First(&current).Error
	if err == nil {
		return apperror.Conflict("user already has an identity for this provider")
	}
	if !isNotFound(err) {
		return err
	}
	identity := model.AuthIdentity{
		TenantID: user.TenantID, Provider: provider, Subject: subject, UserID: userID, Email: truncate(email, 255),
	}
	return i.db.WithContext(ctx).Create(&identity).Error
}
