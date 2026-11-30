package job

import (
	"encoding/json"
	"strings"
	"time"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

type listQuery struct {
	Name   string
	Status string
}

func (q listQuery) Validate() error {
	return validate.OptionalStatus(q.Status)
}

// Input is the create/update payload for a scheduling task.
type Input struct {
	Name           string `json:"name"`
	JobType        string `json:"job_type"`
	TargetKey      string `json:"target_key"`
	ParamsJSON     string `json:"params_json"`
	CronExpr       string `json:"cron_expr"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	Status         string `json:"status"`
}

// Validate normalizes defaults and checks the task payload before persistence.
func (in *Input) Validate() error {
	in.Name = strings.TrimSpace(in.Name)
	in.JobType = strings.TrimSpace(in.JobType)
	in.TargetKey = strings.TrimSpace(in.TargetKey)
	in.CronExpr = strings.TrimSpace(in.CronExpr)
	if err := validate.Required(in.Name, "name"); err != nil {
		return err
	}
	if err := validate.MaxLen(in.Name, 100, "name"); err != nil {
		return err
	}
	if err := validate.Required(in.TargetKey, "target_key"); err != nil {
		return err
	}
	if !validCron(in.CronExpr) {
		return apperror.Invalid("invalid cron expression")
	}
	if in.TimeoutSeconds <= 0 {
		in.TimeoutSeconds = 60
	}
	if in.TimeoutSeconds > 3600 {
		return apperror.Invalid("job timeout must not exceed 3600 seconds")
	}
	if in.Status == "" {
		in.Status = validate.StatusDisabled
	}
	if err := validate.Status(in.Status); err != nil {
		return err
	}
	if in.ParamsJSON == "" {
		in.ParamsJSON = "{}"
	}
	if err := validate.MaxLen(in.ParamsJSON, 4096, "params_json"); err != nil {
		return err
	}
	if !json.Valid([]byte(in.ParamsJSON)) {
		return apperror.Invalid("params_json must be valid JSON")
	}
	return validate.OneOf(in.JobType, "job_type", TypeGo, TypeHTTP)
}

// StatusInput is the enable/disable payload.
type StatusInput struct {
	Status string `json:"status"`
}

// Normalize validates the status payload.
func (in *StatusInput) Normalize() error {
	if in.Status == "" {
		return apperror.Invalid("invalid job status")
	}
	return validate.Status(in.Status)
}

// View is the API projection of a task.
type View struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	JobType        string  `json:"job_type"`
	TargetKey      string  `json:"target_key"`
	ParamsJSON     string  `json:"params_json"`
	CronExpr       string  `json:"cron_expr"`
	TimeoutSeconds int     `json:"timeout_seconds"`
	Status         string  `json:"status"`
	CreatedAt      string  `json:"created_at"`
	NextRunAt      *string `json:"next_run_at"`
}

// RunView is the API projection of a task run.
type RunView struct {
	ID           int64   `json:"id"`
	JobID        int64   `json:"job_id"`
	JobName      string  `json:"job_name"`
	TriggerType  string  `json:"trigger_type"`
	ScheduledAt  *string `json:"scheduled_at"`
	StartedAt    string  `json:"started_at"`
	FinishedAt   *string `json:"finished_at"`
	Status       string  `json:"status"`
	DurationMS   int64   `json:"duration_ms"`
	ErrorMessage string  `json:"error_message"`
	RequestID    string  `json:"request_id"`
}

// IDView is returned by create endpoints.
type IDView struct {
	ID int64 `json:"id"`
}

func formatTime(value time.Time) string {
	return value.Format("2006-01-02 15:04:05")
}

func formatTimePtr(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.Format("2006-01-02 15:04:05")
	return &formatted
}
