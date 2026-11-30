package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"gorm.io/gorm"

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
		if err := seedDictionaries(tx); err != nil {
			return err
		}
		if err := seedJobs(tx); err != nil {
			return err
		}
		return nil
	})
}

func seedAdmin(tx *gorm.DB, cfg *Config, logger *slog.Logger) error {
	var role model.Role
	err := tx.Where("tenant_id = ? AND code = ?", auth.DefaultTenantID, "super_admin").First(&role).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		role = model.Role{TenantID: auth.DefaultTenantID, Code: "super_admin", Name: "超级管理员", DataScope: "all", Status: "enabled"}
		if err := tx.Create(&role).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	var org model.Org
	err = tx.Where("tenant_id = ? AND code = ?", auth.DefaultTenantID, "headquarters").First(&org).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		org = model.Org{TenantID: auth.DefaultTenantID, Name: "总部", Code: "headquarters", Sort: 1, Status: "enabled"}
		if err := tx.Create(&org).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	var position model.Position
	err = tx.Where("tenant_id = ? AND code = ?", auth.DefaultTenantID, "administrator").First(&position).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		position = model.Position{TenantID: auth.DefaultTenantID, Name: "系统管理员", Code: "administrator", Sort: 1, Status: "enabled"}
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
	err = tx.Where("tenant_id = ? AND username = ?", auth.DefaultTenantID, username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		if cfg.Admin.Password == "" {
			return fmt.Errorf("admin.password is required to initialize the admin account")
		}
		hash, hashErr := auth.HashPassword(cfg.Admin.Password)
		if hashErr != nil {
			return hashErr
		}
		user = model.User{
			TenantID: auth.DefaultTenantID, OrgID: &org.ID, Username: username, PasswordHash: hash,
			Nickname: "超级管理员", Status: "enabled",
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		logger.Info("initial administrator created", "username", username)
	} else if err != nil {
		return err
	}
	if err := tx.Where("tenant_id = ? AND user_id = ? AND role_id = ?", auth.DefaultTenantID, user.ID, role.ID).
		FirstOrCreate(&model.UserRole{TenantID: auth.DefaultTenantID, UserID: user.ID, RoleID: role.ID}).Error; err != nil {
		return err
	}
	if err := tx.Where("tenant_id = ? AND user_id = ? AND position_id = ?", auth.DefaultTenantID, user.ID, position.ID).
		FirstOrCreate(&model.UserPosition{TenantID: auth.DefaultTenantID, UserID: user.ID, PositionID: position.ID}).Error; err != nil {
		return err
	}
	return nil
}

func grantSuperAdminMenus(tx *gorm.DB) error {
	var superRole model.Role
	if err := tx.Where("tenant_id = ? AND code = ?", auth.DefaultTenantID, "super_admin").First(&superRole).Error; err != nil {
		return err
	}
	return tx.Exec(`
		INSERT INTO sys_role_menus (tenant_id, role_id, menu_id)
		SELECT ?, ?, m.id FROM sys_menus m
		WHERE m.tenant_id = ? AND m.deleted_at IS NULL
		ON CONFLICT (tenant_id, role_id, menu_id) DO NOTHING`,
		auth.DefaultTenantID, superRole.ID, auth.DefaultTenantID).Error
}

func seedDictionaries(tx *gorm.DB) error {
	dicts := []struct {
		Code  string
		Name  string
		Items []model.DictItem
	}{
		{Code: "user_status", Name: "用户状态", Items: []model.DictItem{{Label: "启用", Value: "enabled", Color: "green"}, {Label: "停用", Value: "disabled", Color: "red"}}},
		{Code: "file_type", Name: "文件类型", Items: []model.DictItem{{Label: "图片", Value: "image"}, {Label: "文档", Value: "document"}, {Label: "音视频", Value: "media"}, {Label: "压缩包", Value: "archive"}, {Label: "其他", Value: "other"}}},
		{Code: "job_status", Name: "任务状态", Items: []model.DictItem{{Label: "启用", Value: "enabled", Color: "green"}, {Label: "停用", Value: "disabled", Color: "default"}}},
	}
	for _, def := range dicts {
		var dict model.DictType
		err := tx.Where("tenant_id = ? AND code = ?", auth.DefaultTenantID, def.Code).First(&dict).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			dict = model.DictType{TenantID: auth.DefaultTenantID, Code: def.Code, Name: def.Name, Status: "enabled"}
			if err := tx.Create(&dict).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		for i, item := range def.Items {
			item.TenantID = auth.DefaultTenantID
			item.DictTypeID = dict.ID
			item.Status = "enabled"
			item.Sort = i + 1
			if err := tx.Where("tenant_id = ? AND dict_type_id = ? AND value = ?", auth.DefaultTenantID, dict.ID, item.Value).
				FirstOrCreate(&item).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func seedJobs(tx *gorm.DB) error {
	jobs := []model.Job{
		{TenantID: auth.DefaultTenantID, Name: "清理过期日志", JobType: "go", TargetKey: "cleanup_logs", ParamsJSON: "{}", CronExpr: "0 3 * * *", TimeoutSeconds: 300, Status: "disabled"},
		{TenantID: auth.DefaultTenantID, Name: "清理已删除文件", JobType: "go", TargetKey: "cleanup_files", ParamsJSON: "{}", CronExpr: "30 3 * * *", TimeoutSeconds: 300, Status: "disabled"},
		{TenantID: auth.DefaultTenantID, Name: "扫描待处理文件", JobType: "go", TargetKey: "scan_pending_files", ParamsJSON: "{}", CronExpr: "*/2 * * * *", TimeoutSeconds: 300, Status: "enabled"},
		{TenantID: auth.DefaultTenantID, Name: "清理任务运行记录", JobType: "go", TargetKey: "cleanup_jobs", ParamsJSON: "{}", CronExpr: "0 4 * * *", TimeoutSeconds: 300, Status: "disabled"},
		{TenantID: auth.DefaultTenantID, Name: "系统心跳", JobType: "go", TargetKey: "system_heartbeat", ParamsJSON: "{}", CronExpr: "*/5 * * * *", TimeoutSeconds: 30, Status: "disabled"},
	}
	for _, item := range jobs {
		if err := tx.Where("tenant_id = ? AND name = ?", auth.DefaultTenantID, item.Name).FirstOrCreate(&item).Error; err != nil {
			return err
		}
	}
	return nil
}
