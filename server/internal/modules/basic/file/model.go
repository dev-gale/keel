package file

import "time"

// Scan status values for the file lifecycle state machine.
const (
	ScanPending  = "pending_scan"
	ScanRunning  = "scanning"
	ScanClean    = "clean"
	ScanInfected = "infected"
	ScanFailed   = "failed"
)

// Record is the file aggregate root.
type Record struct {
	ID           int64
	TenantID     int64
	Provider     string
	Bucket       string
	ObjectKey    string
	OriginalName string
	Extension    string
	MIME         string
	SizeBytes    int64
	SHA256       string
	FileType     string
	Source       string
	BizType      string
	BizID        string
	UploaderID   int64
	Status       string

	ScanStatus           string
	ScanEngine           string
	ScanSignatureVersion string
	ScannedAt            *time.Time
	ScanDurationMS       int64
	ScanResult           string
	ScanError            string
	ScanAttempts         int

	CreatedBy int64
	UpdatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

// Filter narrows the file listing query.
type Filter struct {
	TenantID   int64
	Keyword    string
	FileType   string
	Source     string
	Provider   string
	ScanStatus string
	Page       int
	PageSize   int
	// RestrictUserColumn, when set, joins the uploader against the data scope.
	RestrictUserColumn string
	ScopeCondition     string
	ScopeConditionArg  []any
}

// Page carries one page of file records.
type Page struct {
	Items []Record
	Total int64
}

// ScanBatchResult summarises one ProcessPending pass.
type ScanBatchResult struct {
	Claimed  int
	Clean    int
	Infected int
	Failed   int
}
