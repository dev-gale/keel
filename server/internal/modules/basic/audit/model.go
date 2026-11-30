package audit

import (
	"time"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/datascope"
)

const (
	TypeOperation = "operation"
	TypeLogin     = "login"
	TypeRequest   = "request"

	ResultSucceeded = "succeeded"
	ResultDenied    = "denied"
	ResultFailed    = "failed"
)

// LogEntry holds one operation, login, or request log.
type LogEntry model.SysLog

type LogFilter struct {
	Type      string
	TenantID  int64
	UserID    int64
	Username  string
	Module    string
	Action    string
	RequestID string
	Method    string
	RoutePath string
	Success   *bool
	Result    string
	Mine      bool
	StartAt   *time.Time
	EndAt     *time.Time
	Page      int
	PageSize  int
	Scope     datascope.Scope
}

type LogPage struct {
	Items []LogEntry
	Total int64
}
