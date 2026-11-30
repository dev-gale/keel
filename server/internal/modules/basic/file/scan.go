package file

import (
	"context"
	"errors"
	"fmt"
	"time"

	"keel/server/internal/shared/apperror"
)

// ScanFile scans one claimed file and persists the verdict.
func (s *Service) ScanFile(ctx context.Context, fileID int64) (*Record, error) {
	if s.scanner == nil {
		return nil, apperror.Wrap(apperror.CodeUnavailable, 503, "file scanner is unavailable", nil)
	}
	record, err := s.repo.ClaimForScan(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if err := s.repo.MarkScanning(ctx, record.ID, record.ScanAttempts); err != nil {
		return nil, err
	}
	provider, ok := s.store.Get(record.Provider)
	if !ok {
		s.markScanFailure(ctx, &record, errors.New("storage provider unavailable"))
		return nil, providerUnavailable()
	}
	scanCtx, cancel := context.WithTimeout(ctx, s.cfg.ScanTimeout)
	defer cancel()
	reader, err := provider.Open(scanCtx, record.ObjectKey)
	if err != nil {
		s.markScanFailure(ctx, &record, err)
		return nil, err
	}
	result, scanErr := s.scanner.Scan(scanCtx, reader, record.SizeBytes)
	_ = reader.Close()
	if scanErr != nil {
		s.markScanFailure(ctx, &record, scanErr)
		return nil, scanErr
	}
	finished := time.Now()
	update := ScanUpdate{
		Status: result.Status, Engine: result.Engine, SignatureVersion: result.SignatureVersion,
		ScannedAt: &finished, DurationMS: result.Duration.Milliseconds(),
		Result: truncateScanText(result.Detail), Attempts: record.ScanAttempts,
	}
	if err := s.repo.UpdateScanResult(context.WithoutCancel(ctx), record.ID, update); err != nil {
		return nil, err
	}
	s.recordScanMetric(result.Status)
	return s.Get(context.WithoutCancel(ctx), record.TenantID, record.ID)
}

// ProcessPending scans up to limit pending files.
func (s *Service) ProcessPending(ctx context.Context, limit int) (ScanBatchResult, error) {
	var result ScanBatchResult
	if !s.cfg.ScanEnabled {
		return result, nil
	}
	if limit <= 0 || limit > 100 {
		limit = s.cfg.ScanBatch
	}
	cutoff := time.Now().Add(-maxDuration(s.cfg.ScanTimeout*3, 5*time.Minute))
	if err := s.repo.RequeueInterrupted(ctx, s.cfg.MaxAttempts, cutoff); err != nil {
		return result, err
	}
	ids, err := s.repo.ListPendingIDs(ctx, limit)
	if err != nil {
		return result, err
	}
	for _, id := range ids {
		scanned, err := s.ScanFile(ctx, id)
		if errors.Is(err, ErrNotPending) {
			continue
		}
		result.Claimed++
		if err != nil {
			result.Failed++
			continue
		}
		switch scanned.ScanStatus {
		case ScanClean:
			result.Clean++
		case ScanInfected:
			result.Infected++
		default:
			result.Failed++
		}
	}
	if result.Failed > 0 {
		return result, fmt.Errorf("%d file scans require attention", result.Failed)
	}
	return result, nil
}

// Rescan queues one file for a fresh scan.
func (s *Service) Rescan(ctx context.Context, tenantID, fileID, actorID int64) (*Record, error) {
	if !s.cfg.ScanEnabled {
		return nil, scanDisabled()
	}
	existing, err := s.repo.Get(ctx, tenantID, fileID)
	if err != nil {
		return nil, err
	}
	if existing.Status != "active" {
		return nil, fileNotFound()
	}
	if existing.ScanStatus == ScanRunning {
		return nil, scanRunningErr()
	}
	affected, err := s.repo.ResetForRescan(ctx, tenantID, fileID, actorID)
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, scanNotQueued()
	}
	if s.cfg.InlineScan {
		if _, err := s.ScanFile(ctx, fileID); err != nil {
			s.logger.Warn("inline file rescan failed", "file_id", fileID, "error", err)
		}
	}
	return s.Get(ctx, tenantID, fileID)
}

// RescanAll queues every active file of the tenant.
func (s *Service) RescanAll(ctx context.Context, tenantID, actorID int64) (int64, error) {
	if !s.cfg.ScanEnabled {
		return 0, scanDisabled()
	}
	return s.repo.ResetAllForRescan(ctx, tenantID, actorID)
}

func (s *Service) markScanFailure(ctx context.Context, record *Record, scanErr error) {
	nextStatus := ScanPending
	if record.ScanAttempts >= s.cfg.MaxAttempts {
		nextStatus = ScanFailed
	}
	update := ScanUpdate{
		Status: nextStatus, Engine: s.scanner.Name(), Error: truncateScanText(scanErr.Error()),
		Attempts: record.ScanAttempts,
	}
	if err := s.repo.UpdateScanResult(context.WithoutCancel(ctx), record.ID, update); err != nil {
		s.logger.Error("persist file scan failure", "file_id", record.ID, "error", err)
	}
	s.recordScanMetric("error")
	s.logger.Warn("file scan failed", "file_id", record.ID, "attempts", record.ScanAttempts, "status", nextStatus, "error", scanErr)
}

func truncateScanText(value string) string {
	if len(value) <= 1000 {
		return value
	}
	return value[:1000]
}

func maxDuration(a, b time.Duration) time.Duration {
	if a > b {
		return a
	}
	return b
}
