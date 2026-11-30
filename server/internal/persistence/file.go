package persistence

import (
	"time"
)

type File struct {
	SoftAuditBase
	Provider     string `json:"provider"`
	Bucket       string `json:"bucket"`
	ObjectKey    string `json:"object_key"`
	OriginalName string `json:"original_name"`
	Extension    string `json:"extension"`
	MIME         string `json:"mime"`
	SizeBytes    int64  `json:"size_bytes"`
	SHA256       string `json:"sha256"`
	FileType     string `json:"file_type"`
	Source       string `json:"source"`
	BizType      string `json:"biz_type"`
	BizID        string `json:"biz_id"`
	UploaderID   int64  `json:"uploader_id"`
	Status       string `json:"status"`

	ScanStatus           string     `json:"scan_status"`
	ScanEngine           string     `json:"scan_engine"`
	ScanSignatureVersion string     `json:"scan_signature_version"`
	ScannedAt            *time.Time `json:"scanned_at"`
	ScanDurationMS       int64      `json:"scan_duration_ms"`
	ScanResult           string     `json:"scan_result"`
	ScanError            string     `json:"scan_error"`
	ScanAttempts         int        `json:"scan_attempts"`
}

func (File) TableName() string { return "sys_files" }
