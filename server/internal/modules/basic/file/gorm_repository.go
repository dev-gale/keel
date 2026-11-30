package file

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/database"
)

// GormRepository is the GORM-backed file Repository.
type GormRepository struct{ db *gorm.DB }

func NewGormRepository(db *gorm.DB) *GormRepository {
	return &GormRepository{db: db}
}

func scopeFiles(query *gorm.DB, filter Filter) *gorm.DB {
	if filter.ScopeCondition == "" {
		return query
	}
	return query.Where("EXISTS (SELECT 1 FROM sys_users scope_user WHERE scope_user.id = sys_files.uploader_id AND ("+
		filter.ScopeCondition+"))", filter.ScopeConditionArg...)
}

func (r *GormRepository) List(ctx context.Context, filter Filter) (Page, error) {
	query := scopeFiles(r.db.WithContext(ctx).Model(&model.File{}).
		Where("sys_files.tenant_id = ? AND sys_files.status = 'active'", filter.TenantID), filter)
	if filter.Keyword != "" {
		query = query.Where("original_name ILIKE ?", "%"+filter.Keyword+"%")
	}
	if filter.FileType != "" {
		query = query.Where("file_type = ?", filter.FileType)
	}
	if filter.Source != "" {
		query = query.Where("source = ?", filter.Source)
	}
	if filter.Provider != "" {
		query = query.Where("provider = ?", filter.Provider)
	}
	if filter.ScanStatus != "" {
		query = query.Where("scan_status = ?", filter.ScanStatus)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return Page{}, err
	}
	var rows []model.File
	if err := query.Order("sys_files.id DESC").Offset((filter.Page - 1) * filter.PageSize).Limit(filter.PageSize).Find(&rows).Error; err != nil {
		return Page{}, err
	}
	items := make([]Record, 0, len(rows))
	for _, row := range rows {
		items = append(items, toRecord(row))
	}
	return Page{Items: items, Total: total}, nil
}

func (r *GormRepository) Get(ctx context.Context, tenantID, id int64) (Record, error) {
	var row model.File
	if err := r.db.WithContext(ctx).Where("id = ? AND tenant_id = ? AND status = 'active'", id, tenantID).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return Record{}, notFound()
		}
		return Record{}, err
	}
	return toRecord(row), nil
}

func (r *GormRepository) Create(ctx context.Context, entry *Record) error {
	row := toPO(*entry)
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return database.DBError(err)
	}
	entry.ID = row.ID
	entry.CreatedAt = row.CreatedAt
	entry.UpdatedAt = row.UpdatedAt
	return nil
}

func (r *GormRepository) MarkDeleted(ctx context.Context, tenantID, id, actorID int64) (int64, error) {
	result := r.db.WithContext(ctx).Model(&model.File{}).
		Where("id = ? AND tenant_id = ? AND status = 'active'", id, tenantID).
		Updates(map[string]any{"status": "deleted", "updated_by": actorID})
	return result.RowsAffected, result.Error
}

func (r *GormRepository) Purge(ctx context.Context, tenantID, id int64) error {
	return r.db.WithContext(ctx).Where("id = ? AND tenant_id = ?", id, tenantID).Delete(&model.File{}).Error
}

func (r *GormRepository) CountAccessible(ctx context.Context, tenantID, id int64, filter Filter) (int64, error) {
	query := scopeFiles(r.db.WithContext(ctx).Model(&model.File{}).
		Where("sys_files.id = ? AND sys_files.tenant_id = ? AND sys_files.status = 'active'", id, tenantID), filter)
	var count int64
	err := query.Count(&count).Error
	return count, err
}

func (r *GormRepository) ListDeletedBefore(ctx context.Context, before time.Time, limit int) ([]Record, error) {
	var rows []model.File
	if err := r.db.WithContext(ctx).Unscoped().
		Where("deleted_at IS NOT NULL AND deleted_at < ?", before).Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]Record, 0, len(rows))
	for _, row := range rows {
		items = append(items, toRecord(row))
	}
	return items, nil
}

func (r *GormRepository) PurgeHard(ctx context.Context, id int64) error {
	return r.db.WithContext(ctx).Unscoped().Delete(&model.File{}, id).Error
}

func (r *GormRepository) RequeueInterrupted(ctx context.Context, maxAttempts int, cutoff time.Time) error {
	return r.db.WithContext(ctx).Exec(`
		UPDATE sys_files
		SET scan_status = CASE WHEN scan_attempts >= ? THEN 'failed' ELSE 'pending_scan' END,
		    scan_error = 'scan interrupted or timed out',
		    updated_at = now()
		WHERE deleted_at IS NULL AND status = 'active' AND scan_status = 'scanning' AND updated_at < ?`,
		maxAttempts, cutoff,
	).Error
}

func (r *GormRepository) ListPendingIDs(ctx context.Context, limit int) ([]int64, error) {
	var rows []model.File
	if err := r.db.WithContext(ctx).Select("id").
		Where("deleted_at IS NULL AND status = 'active' AND scan_status = 'pending_scan'").
		Order("id ASC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids, nil
}

func (r *GormRepository) ClaimForScan(ctx context.Context, id int64) (Record, error) {
	var row model.File
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where("id = ? AND deleted_at IS NULL AND status = 'active'", id).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotPending
			}
			return err
		}
		if row.ScanStatus != ScanPending {
			return ErrNotPending
		}
		row.ScanAttempts++
		return tx.Model(&model.File{}).Where("id = ?", row.ID).Updates(map[string]any{
			"scan_status": ScanRunning, "scan_attempts": row.ScanAttempts,
		}).Error
	})
	if err != nil {
		return Record{}, err
	}
	row.ScanStatus = ScanRunning
	return toRecord(row), nil
}

func (r *GormRepository) MarkScanning(ctx context.Context, id int64, attempts int) error {
	return r.db.WithContext(ctx).Model(&model.File{}).Where("id = ?", id).Updates(map[string]any{
		"scan_status": ScanRunning, "scan_attempts": attempts,
	}).Error
}

func (r *GormRepository) UpdateScanResult(ctx context.Context, id int64, update ScanUpdate) error {
	values := map[string]any{
		"scan_status": update.Status, "scan_engine": update.Engine,
		"scan_signature_version": update.SignatureVersion, "scanned_at": update.ScannedAt,
		"scan_duration_ms": update.DurationMS, "scan_result": update.Result, "scan_error": update.Error,
	}
	if update.Attempts > 0 {
		values["scan_attempts"] = update.Attempts
	}
	return r.db.WithContext(ctx).Model(&model.File{}).Where("id = ?", id).Updates(values).Error
}

func (r *GormRepository) ResetForRescan(ctx context.Context, tenantID, id, actorID int64) (int64, error) {
	result := r.db.WithContext(ctx).Model(&model.File{}).
		Where("id = ? AND tenant_id = ? AND status = 'active' AND scan_status <> 'scanning'", id, tenantID).
		Updates(r.rescanValues(actorID))
	return result.RowsAffected, result.Error
}

func (r *GormRepository) ResetAllForRescan(ctx context.Context, tenantID, actorID int64) (int64, error) {
	result := r.db.WithContext(ctx).Model(&model.File{}).
		Where("tenant_id = ? AND status = 'active' AND scan_status <> 'scanning'", tenantID).
		Updates(r.rescanValues(actorID))
	return result.RowsAffected, result.Error
}

func (r *GormRepository) rescanValues(actorID int64) map[string]any {
	return map[string]any{
		"scan_status": ScanPending, "scan_attempts": 0, "scan_error": "", "scan_result": "",
		"scan_engine": "", "scan_signature_version": "", "scanned_at": nil, "scan_duration_ms": 0,
		"updated_by": actorID,
	}
}

func toRecord(row model.File) Record {
	return Record{
		ID: row.ID, TenantID: row.TenantID, Provider: row.Provider, Bucket: row.Bucket, ObjectKey: row.ObjectKey,
		OriginalName: row.OriginalName, Extension: row.Extension, MIME: row.MIME, SizeBytes: row.SizeBytes,
		SHA256: row.SHA256, FileType: row.FileType, Source: row.Source, BizType: row.BizType, BizID: row.BizID,
		UploaderID: row.UploaderID, Status: row.Status,
		ScanStatus: row.ScanStatus, ScanEngine: row.ScanEngine, ScanSignatureVersion: row.ScanSignatureVersion,
		ScannedAt: row.ScannedAt, ScanDurationMS: row.ScanDurationMS, ScanResult: row.ScanResult,
		ScanError: row.ScanError, ScanAttempts: row.ScanAttempts,
		CreatedBy: row.CreatedBy, UpdatedBy: row.UpdatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func toPO(entry Record) model.File {
	return model.File{
		SoftAuditBase: model.SoftAuditBase{AuditBase: model.AuditBase{
			Base: model.Base{ID: entry.ID}, TenantID: entry.TenantID,
			CreatedBy: entry.CreatedBy, UpdatedBy: entry.UpdatedBy,
		}},
		Provider: entry.Provider, Bucket: entry.Bucket, ObjectKey: entry.ObjectKey,
		OriginalName: entry.OriginalName, Extension: entry.Extension, MIME: entry.MIME,
		SizeBytes: entry.SizeBytes, SHA256: entry.SHA256, FileType: entry.FileType, Source: entry.Source,
		BizType: entry.BizType, BizID: entry.BizID, UploaderID: entry.UploaderID, Status: entry.Status,
		ScanStatus: entry.ScanStatus, ScanEngine: entry.ScanEngine,
		ScanSignatureVersion: entry.ScanSignatureVersion, ScannedAt: entry.ScannedAt,
		ScanDurationMS: entry.ScanDurationMS, ScanResult: entry.ScanResult, ScanError: entry.ScanError,
		ScanAttempts: entry.ScanAttempts,
	}
}

func notFound() error { return fileNotFound() }
