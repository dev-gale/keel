package file

import (
	"encoding/base64"
	"strings"

	"keel/server/internal/shared/apperror"
)

const downloadTicketSize = 32

var downloadTicketEncoding = base64.RawURLEncoding.Strict()

type downloadQuery struct {
	Tickets []string
}

func (q downloadQuery) Validate() error {
	if len(q.Tickets) != 1 {
		return invalidDownloadTicket()
	}
	ticket := q.Tickets[0]
	if len(ticket) != downloadTicketEncoding.EncodedLen(downloadTicketSize) || strings.ContainsAny(ticket, "\r\n") {
		return invalidDownloadTicket()
	}
	if _, err := downloadTicketEncoding.DecodeString(ticket); err != nil {
		return invalidDownloadTicket()
	}
	return nil
}

func invalidDownloadTicket() error {
	return apperror.Unauthorized("invalid or expired download ticket")
}

// View is the API projection of a file record.
type View struct {
	ID                   int64   `json:"id"`
	Provider             string  `json:"provider"`
	Bucket               string  `json:"bucket"`
	ObjectKey            string  `json:"object_key"`
	OriginalName         string  `json:"original_name"`
	Extension            string  `json:"extension"`
	MIME                 string  `json:"mime"`
	SizeBytes            int64   `json:"size_bytes"`
	SHA256               string  `json:"sha256"`
	FileType             string  `json:"file_type"`
	Source               string  `json:"source"`
	BizType              string  `json:"biz_type"`
	BizID                string  `json:"biz_id"`
	UploaderID           int64   `json:"uploader_id"`
	Status               string  `json:"status"`
	ScanStatus           string  `json:"scan_status"`
	ScanEngine           string  `json:"scan_engine"`
	ScanSignatureVersion string  `json:"scan_signature_version"`
	ScannedAt            *string `json:"scanned_at"`
	ScanDurationMS       int64   `json:"scan_duration_ms"`
	ScanResult           string  `json:"scan_result"`
	ScanError            string  `json:"scan_error"`
	ScanAttempts         int     `json:"scan_attempts"`
	CreatedAt            string  `json:"created_at"`
}

func toView(entry Record) View {
	view := View{
		ID: entry.ID, Provider: entry.Provider, Bucket: entry.Bucket, ObjectKey: entry.ObjectKey,
		OriginalName: entry.OriginalName, Extension: entry.Extension, MIME: entry.MIME,
		SizeBytes: entry.SizeBytes, SHA256: entry.SHA256, FileType: entry.FileType, Source: entry.Source,
		BizType: entry.BizType, BizID: entry.BizID, UploaderID: entry.UploaderID, Status: entry.Status,
		ScanStatus: entry.ScanStatus, ScanEngine: entry.ScanEngine,
		ScanSignatureVersion: entry.ScanSignatureVersion, ScanDurationMS: entry.ScanDurationMS,
		ScanResult: entry.ScanResult, ScanError: entry.ScanError, ScanAttempts: entry.ScanAttempts,
		CreatedAt: entry.CreatedAt.Format("2006-01-02 15:04:05"),
	}
	if entry.ScannedAt != nil {
		formatted := entry.ScannedAt.Format("2006-01-02 15:04:05")
		view.ScannedAt = &formatted
	}
	return view
}
