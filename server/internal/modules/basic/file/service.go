package file

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"time"
)

// ErrNotPending reports that a file was not claimable for scanning.
var ErrNotPending = errors.New("file is not pending scan")

// Config is the storage and scanning configuration consumed by the service.
type Config struct {
	MaxUploadMB int
	ScanEnabled bool
	InlineScan  bool
	ScanTimeout time.Duration
	ScanBatch   int
	MaxAttempts int
}

// Service implements the file use cases.
type Service struct {
	repo    Repository
	store   ObjectStore
	scanner Scanner
	metrics Metrics
	logger  *slog.Logger
	cfg     Config
}

func NewService(repo Repository, store ObjectStore, scanner Scanner, metrics Metrics, logger *slog.Logger, cfg Config) *Service {
	return &Service{repo: repo, store: store, scanner: scanner, metrics: metrics, logger: logger, cfg: cfg}
}

// UploadOptions carries the multipart form metadata of one upload.
type UploadOptions struct {
	Source  string
	BizType string
	BizID   string
}

// Upload validates, stores and records one uploaded file.
func (s *Service) Upload(ctx context.Context, tenantID, uploaderID int64, header *multipart.FileHeader, content multipart.File, opts UploadOptions) (*Record, error) {
	if !validSource(opts.Source) {
		return nil, invalidSource()
	}
	if len(opts.BizType) > 64 || len(opts.BizID) > 128 {
		return nil, bizTooLong()
	}
	maxBytes := int64(s.cfg.MaxUploadMB) * 1024 * 1024
	if header.Size <= 0 || header.Size > maxBytes {
		return nil, sizeOutOfRange(s.cfg.MaxUploadMB)
	}
	originalName := sanitizeFilename(header.Filename)
	ext := extensionOf(originalName)
	if !allowedExtension(ext) {
		return nil, extensionNotAllowed()
	}
	detected, err := sniffAndRewind(content)
	if err != nil {
		return nil, err
	}
	if forbiddenContent(detected) {
		return nil, contentTypeNotAllowed()
	}
	provider := s.store.Default()
	objectKey := buildObjectKey(tenantID, ext)
	digest, err := putAndHash(ctx, provider, objectKey, content, header.Size, detected)
	if err != nil {
		if s.metrics != nil {
			s.metrics.StorageFailed()
		}
		return nil, storeFailed(err)
	}
	record := &Record{
		TenantID: tenantID, Provider: provider.Name(), Bucket: provider.Bucket(), ObjectKey: objectKey,
		OriginalName: originalName, Extension: trimDot(ext), MIME: detected, SizeBytes: header.Size,
		SHA256: digest, FileType: fileType(ext, detected), Source: opts.Source,
		BizType: opts.BizType, BizID: opts.BizID, UploaderID: uploaderID, Status: "active",
		CreatedBy: uploaderID, UpdatedBy: uploaderID, ScanStatus: ScanPending,
	}
	if !s.cfg.ScanEnabled {
		record.ScanStatus = ScanClean
		record.ScanEngine = "disabled"
		record.ScanResult = "file scanning disabled"
	}
	if err := s.repo.Create(ctx, record); err != nil {
		if deleteErr := provider.Delete(context.WithoutCancel(ctx), objectKey); deleteErr != nil {
			s.logger.Warn("compensate uploaded object deletion", "object_key", objectKey, "error", deleteErr)
		}
		return nil, err
	}
	if s.cfg.ScanEnabled && s.cfg.InlineScan {
		if _, scanErr := s.ScanFile(ctx, record.ID); scanErr != nil {
			s.logger.Warn("inline file scan failed", "file_id", record.ID, "error", scanErr)
		}
		return s.Get(ctx, tenantID, record.ID)
	}
	return record, nil
}

// Get loads one active file record.
func (s *Service) Get(ctx context.Context, tenantID, id int64) (*Record, error) {
	record, err := s.repo.Get(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// Open returns a clean file's metadata and content stream.
func (s *Service) Open(ctx context.Context, tenantID, id int64) (*Record, io.ReadCloser, error) {
	record, err := s.repo.Get(ctx, tenantID, id)
	if err != nil {
		return nil, nil, err
	}
	if record.Status != "active" {
		return nil, nil, fileNotFound()
	}
	provider, ok := s.store.Get(record.Provider)
	if !ok {
		return nil, nil, providerUnavailable()
	}
	if record.ScanStatus != ScanClean {
		return nil, nil, notApproved()
	}
	reader, err := provider.Open(ctx, record.ObjectKey)
	if err != nil {
		if s.metrics != nil {
			s.metrics.StorageFailed()
		}
		return nil, nil, openFailed(err)
	}
	return &record, reader, nil
}

// Delete soft-deletes an active file.
func (s *Service) Delete(ctx context.Context, tenantID, id, actorID int64) error {
	affected, err := s.repo.MarkDeleted(ctx, tenantID, id, actorID)
	if err != nil {
		return err
	}
	if affected == 0 {
		return fileNotFound()
	}
	return s.repo.Purge(ctx, tenantID, id)
}

// Cleanup removes storage objects and rows soft-deleted before the cutoff.
func (s *Service) Cleanup(ctx context.Context, before time.Time, limit int) (int64, error) {
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	records, err := s.repo.ListDeletedBefore(ctx, before, limit)
	if err != nil {
		return 0, err
	}
	var cleaned int64
	for _, record := range records {
		provider, ok := s.store.Get(record.Provider)
		if !ok {
			s.logger.Warn("skip orphan cleanup because provider is unavailable", "provider", record.Provider, "file_id", record.ID)
			continue
		}
		if err := provider.Delete(ctx, record.ObjectKey); err != nil {
			s.logger.Warn("delete storage object", "file_id", record.ID, "error", err)
			continue
		}
		if err := s.repo.PurgeHard(ctx, record.ID); err != nil {
			return cleaned, err
		}
		cleaned++
	}
	return cleaned, nil
}

func (s *Service) recordScanMetric(status string) {
	if s.metrics != nil {
		s.metrics.FileScanned(status)
	}
}
