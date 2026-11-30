package job

import "time"

// Task is the scheduled job aggregate root.
type Task struct {
	ID             int64
	TenantID       int64
	Name           string
	JobType        string
	TargetKey      string
	ParamsJSON     string
	CronExpr       string
	TimeoutSeconds int
	Status         string
	CreatedBy      int64
	UpdatedBy      int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
	NextRunAt      *time.Time
}

// Run records one execution of a task.
type Run struct {
	ID           int64
	TenantID     int64
	JobID        int64
	JobName      string
	TriggerType  string
	ScheduledAt  *time.Time
	StartedAt    time.Time
	FinishedAt   *time.Time
	Status       string
	DurationMS   int64
	ErrorMessage string
	RequestID    string
	CreatedAt    time.Time
}

// Filter narrows the task listing query.
type Filter struct {
	Name               string
	Status             string
	TenantID           int64
	Page               int
	PageSize           int
	RestrictUserColumn string
	ScopeCondition     string
	ScopeConditionArg  []any
}

// Page carries one page of tasks.
type Page struct {
	Items []Task
	Total int64
}

// RunPage carries one page of task runs.
type RunPage struct {
	Items []Run
	Total int64
}

// RunFilter narrows the run listing query.
type RunFilter struct {
	TenantID int64
	JobID    int64
	Page     int
	PageSize int
}

// Job types supported by the scheduler.
const (
	TypeGo   = "go"
	TypeHTTP = "http"
)
