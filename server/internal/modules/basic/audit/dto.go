package audit

import (
	"regexp"
	"strconv"
	"time"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

const maxLogTimeRange = 90 * 24 * time.Hour

// time.Parse also accepts some non-RFC3339 forms, including comma fractions.
var logTimestampPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]+)?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$`)

type logTimeQuery struct {
	StartAt string
	EndAt   string
	start   *time.Time
	end     *time.Time
}

func (q *logTimeQuery) Validate() error {
	start, err := parseLogTime(q.StartAt, "start_at")
	if err != nil {
		return err
	}
	end, err := parseLogTime(q.EndAt, "end_at")
	if err != nil {
		return err
	}
	if start != nil && end != nil {
		if start.After(*end) {
			return apperror.Invalid("start_at must not be after end_at")
		}
		if end.Sub(*start) > maxLogTimeRange {
			return apperror.Invalid("log time range must not exceed 90 days")
		}
	}
	q.start, q.end = start, end
	return nil
}

func parseLogTime(value, field string) (*time.Time, error) {
	if value == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil || !logTimestampPattern.MatchString(value) {
		return nil, apperror.Invalid(field + " must be an RFC3339 timestamp")
	}
	return &parsed, nil
}

type logListQuery struct {
	LogFilter
	logTimeQuery
	success string
	mine    string
}

func (q *logListQuery) Validate() error {
	if q.success != "" {
		success, err := strconv.ParseBool(q.success)
		if err != nil {
			return apperror.Invalid("success must be a boolean")
		}
		q.Success = &success
	}
	if q.mine != "" {
		mine, err := strconv.ParseBool(q.mine)
		if err != nil {
			return apperror.Invalid("mine must be a boolean")
		}
		q.Mine = mine
	}
	return q.LogFilter.ValidateQuery(q.logTimeQuery.StartAt, q.logTimeQuery.EndAt)
}

// ValidateQuery applies the shared log type and time-range rules.
func (f *LogFilter) ValidateQuery(startAt, endAt string) error {
	if f.Type != "" {
		if err := validate.OneOf(f.Type, "type", TypeOperation, TypeLogin, TypeRequest); err != nil {
			return err
		}
	}
	q := logTimeQuery{StartAt: startAt, EndAt: endAt}
	if err := q.Validate(); err != nil {
		return err
	}
	f.StartAt, f.EndAt = q.start, q.end
	return nil
}

type LogView struct {
	ID         int64  `json:"id"`
	Type       string `json:"type"`
	TenantID   int64  `json:"tenant_id"`
	UserID     int64  `json:"user_id"`
	Username   string `json:"username"`
	Module     string `json:"module"`
	Action     string `json:"action"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	DetailJSON string `json:"detail_json"`
	RequestID  string `json:"request_id"`
	Method     string `json:"method"`
	RoutePath  string `json:"route_path"`
	Status     int    `json:"status"`
	LatencyMS  int64  `json:"latency_ms"`
	Result     string `json:"result"`
	StatusCode int    `json:"status_code"`
	Success    *bool  `json:"success"`
	ReasonCode string `json:"reason_code"`
	UserAgent  string `json:"user_agent"`
	SessionID  *int64 `json:"session_id"`
	CreatedAt  string `json:"created_at"`
}

func ToLogView(entry LogEntry) LogView {
	return LogView{
		ID: entry.ID, Type: entry.Type, TenantID: entry.TenantID, UserID: entry.UserID, Username: entry.Username,
		Module: entry.Module, Action: entry.Action, TargetType: entry.TargetType, TargetID: entry.TargetID,
		DetailJSON: entry.DetailJSON, RequestID: entry.RequestID, Method: entry.Method, RoutePath: entry.RoutePath,
		Status: entry.Status, LatencyMS: entry.LatencyMS, Result: entry.Result, StatusCode: entry.StatusCode,
		Success: entry.Success, ReasonCode: entry.ReasonCode, UserAgent: entry.UserAgent, SessionID: entry.SessionID,
		CreatedAt: entry.CreatedAt.Format("2006-01-02 15:04:05"),
	}
}
