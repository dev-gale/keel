package persistence

import (
	"time"
)

type Job struct {
	SoftAuditBase
	Name           string `json:"name"`
	JobType        string `json:"job_type"`
	TargetKey      string `json:"target_key"`
	ParamsJSON     string `json:"params_json"`
	CronExpr       string `json:"cron_expr"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	Status         string `json:"status"`
}

func (Job) TableName() string { return "sys_jobs" }

type JobRun struct {
	Base
	TenantID     int64      `json:"-"`
	JobID        int64      `json:"job_id"`
	JobName      string     `json:"job_name"`
	TriggerType  string     `json:"trigger_type"`
	ScheduledAt  *time.Time `json:"scheduled_at"`
	StartedAt    time.Time  `json:"started_at"`
	FinishedAt   *time.Time `json:"finished_at"`
	Status       string     `json:"status"`
	DurationMS   int64      `json:"duration_ms"`
	ErrorMessage string     `json:"error_message"`
	RequestID    string     `json:"request_id"`
}

func (JobRun) TableName() string { return "sys_job_runs" }
