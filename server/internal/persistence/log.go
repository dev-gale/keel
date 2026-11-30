package persistence

type SysLog struct {
	Base
	Type       string
	TenantID   int64
	UserID     int64
	Username   string
	Module     string
	Action     string
	TargetType string
	TargetID   string
	DetailJSON string `gorm:"default:'{}'"`
	RequestID  string
	Method     string
	RoutePath  string
	Status     int
	LatencyMS  int64
	Result     string
	StatusCode int
	Success    *bool
	ReasonCode string
	UserAgent  string
	SessionID  *int64
}

func (SysLog) TableName() string { return "sys_logs" }
