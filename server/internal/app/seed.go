package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"gorm.io/gorm"

	"keel/server/internal/modules/basic/dictionary"
	"keel/server/internal/modules/basic/job"
	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth"
)

func seed(ctx context.Context, db *gorm.DB, cfg *Config, logger *slog.Logger) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := seedAdmin(tx, cfg, logger); err != nil {
			return err
		}
		if err := grantSuperAdminMenus(tx); err != nil {
			return err
		}
		if err := dictionary.Seed(tx); err != nil {
			return err
		}
		if err := job.Seed(tx); err != nil {
			return err
		}
		return nil
	})
}

func seedAdmin(tx *gorm.DB, cfg *Config, logger *slog.Logger) error {
	var role model.Role
	err := tx.Where("code = ?", "super_admin").First(&role).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		role = model.Role{Code: "super_admin", Name: "超级管理员", DataScope: "all", Status: "enabled"}
		if err := tx.Create(&role).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	var org model.Org
	err = tx.Where("code = ?", "headquarters").First(&org).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		org = model.Org{Name: "总部", Code: "headquarters", Sort: 1, Status: "enabled"}
		if err := tx.Create(&org).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	var position model.Position
	err = tx.Where("code = ?", "administrator").First(&position).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		position = model.Position{Name: "系统管理员", Code: "administrator", Sort: 1, Status: "enabled"}
		if err := tx.Create(&position).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	username := strings.ToLower(strings.TrimSpace(cfg.Admin.Username))
	if username == "" {
		return fmt.Errorf("admin.username is required")
	}
	var user model.User
	err = tx.Where("username = ?", username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if cfg.Admin.Password == "" {
			return fmt.Errorf("admin.password is required to initialize the admin account")
		}
		hash, hashErr := auth.HashPassword(cfg.Admin.Password)
		if hashErr != nil {
			return hashErr
		}
		user = model.User{
			OrgID: &org.ID, Username: username, PasswordHash: hash,
			Nickname: "超级管理员", Status: "enabled",
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		logger.Info("initial administrator created", "username", username)
	} else if err != nil {
		return err
	}
	if err := tx.Where("user_id = ? AND role_id = ?", user.ID, role.ID).
		FirstOrCreate(&model.UserRole{UserID: user.ID, RoleID: role.ID}).Error; err != nil {
		return err
	}
	if err := tx.Where("user_id = ? AND position_id = ?", user.ID, position.ID).
		FirstOrCreate(&model.UserPosition{UserID: user.ID, PositionID: position.ID}).Error; err != nil {
		return err
	}
	return nil
}

func grantSuperAdminMenus(tx *gorm.DB) error {
	var superRole model.Role
	if err := tx.Where("code = ?", "super_admin").First(&superRole).Error; err != nil {
		return err
	}
	return tx.Exec(`
		INSERT INTO sys_role_menus (role_id, menu_id)
		SELECT ?, m.id FROM sys_menus m
		WHERE m.deleted_at IS NULL
		ON CONFLICT (role_id, menu_id) DO NOTHING`, superRole.ID).Error
}
