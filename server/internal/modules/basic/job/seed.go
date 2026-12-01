package job

import (
	"gorm.io/gorm"

	model "keel/server/internal/persistence"
)

// Seed initializes the default job data in the caller's transaction.
func Seed(tx *gorm.DB) error {
	jobs := []model.Job{
		{Name: "清理过期日志", JobType: "go", TargetKey: "cleanup_logs", ParamsJSON: "{}", CronExpr: "0 3 * * *", TimeoutSeconds: 300, Status: "disabled"},
		{Name: "清理已删除文件", JobType: "go", TargetKey: "cleanup_files", ParamsJSON: "{}", CronExpr: "30 3 * * *", TimeoutSeconds: 300, Status: "disabled"},
		{Name: "扫描待处理文件", JobType: "go", TargetKey: "scan_pending_files", ParamsJSON: "{}", CronExpr: "*/2 * * * *", TimeoutSeconds: 300, Status: "enabled"},
		{Name: "清理任务运行记录", JobType: "go", TargetKey: "cleanup_jobs", ParamsJSON: "{}", CronExpr: "0 4 * * *", TimeoutSeconds: 300, Status: "disabled"},
		{Name: "系统心跳", JobType: "go", TargetKey: "system_heartbeat", ParamsJSON: "{}", CronExpr: "*/5 * * * *", TimeoutSeconds: 30, Status: "disabled"},
	}
	for _, item := range jobs {
		if err := tx.Where("name = ?", item.Name).FirstOrCreate(&item).Error; err != nil {
			return err
		}
	}
	return nil
}
