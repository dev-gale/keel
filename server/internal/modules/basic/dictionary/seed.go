package dictionary

import (
	"errors"

	"gorm.io/gorm"

	model "keel/server/internal/persistence"
)

// Seed initializes the default dictionary data in the caller's transaction.
func Seed(tx *gorm.DB) error {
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
		err := tx.Where("code = ?", def.Code).First(&dict).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			dict = model.DictType{Code: def.Code, Name: def.Name, Status: "enabled"}
			if err := tx.Create(&dict).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		for i, item := range def.Items {
			item.DictTypeID = dict.ID
			item.Status = "enabled"
			item.Sort = i + 1
			if err := tx.Where("dict_type_id = ? AND value = ?", dict.ID, item.Value).
				FirstOrCreate(&item).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
