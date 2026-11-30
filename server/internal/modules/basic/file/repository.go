package file

import (
	"context"
	"io"
	"time"
)

// Repository persists the file aggregate.
type Repository interface {
	List(ctx context.Context, filter Filter) (Page, error)
	Get(ctx context.Context, tenantID, id int64) (Record, error)
	Create(ctx context.Context, entry *Record) error
	MarkDeleted(ctx context.Context, tenantID, id, actorID int64) (int64, error)
	Purge(ctx context.Context, tenantID, id int64) error
	CountAccessible(ctx context.Context, tenantID, id int64, filter Filter) (int64, error)
	ListDeletedBefore(ctx context.Context, before time.Time, limit int) ([]Record, error)
	PurgeHard(ctx context.Context, id int64) error

	RequeueInterrupted(ctx context.Context, maxAttempts int, cutoff time.Time) error
	ListPendingIDs(ctx context.Context, limit int) ([]int64, error)
	ClaimForScan(ctx context.Context, id int64) (Record, error)
	MarkScanning(ctx context.Context, id int64, attempts int) error
	UpdateScanResult(ctx context.Context, id int64, updates ScanUpdate) error
	ResetForRescan(ctx context.Context, tenantID, id, actorID int64) (int64, error)
	ResetAllForRescan(ctx context.Context, tenantID, actorID int64) (int64, error)
}

// ScanUpdate carries the scan outcome fields written back to storage.
type ScanUpdate struct {
	Status           string
	Engine           string
	SignatureVersion string
	ScannedAt        *time.Time
	DurationMS       int64
	Result           string
	Error            string
	Attempts         int
}

// ObjectStore abstracts the storage providers (local, Qiniu, COS).
type ObjectStore interface {
	Default() StoredObject
	Get(provider string) (StoredObject, bool)
}

// StoredObject is one configured storage backend.
type StoredObject interface {
	Name() string
	Bucket() string
	Put(ctx context.Context, key string, reader io.Reader, size int64, contentTypes ...string) error
	Open(ctx context.Context, key string) (io.ReadCloser, error)
	Delete(ctx context.Context, key string) error
}

// Scanner inspects file content for malware.
type Scanner interface {
	Name() string
	Scan(ctx context.Context, reader io.Reader, size int64) (ScanResult, error)
}

// ScanResult is the scanner verdict.
type ScanResult struct {
	Status           string
	Engine           string
	Detail           string
	SignatureVersion string
	Duration         time.Duration
}

// Metrics receives file counters; nil implementations are ignored.
type Metrics interface {
	StorageFailed()
	FileScanned(status string)
}
