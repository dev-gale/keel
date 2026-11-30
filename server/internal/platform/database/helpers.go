package database

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	"keel/server/internal/shared/apperror"
)

// DBError maps storage errors onto the shared application error vocabulary so
// every submodule returns the same codes for the same conditions.
func DBError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apperror.NotFound("resource not found")
	}
	message := strings.ToLower(err.Error())
	if strings.Contains(message, "duplicate key") || strings.Contains(message, "unique constraint") {
		return apperror.Conflict("a record with the same unique value already exists")
	}
	if strings.Contains(message, "foreign key") {
		return apperror.Invalid("a related record does not exist")
	}
	return err
}

// ValidateIDs confirms that every id exists in the tenant-scoped table.
func ValidateIDs(tx *gorm.DB, table string, tenant int64, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	unique := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id < 1 {
			return apperror.Invalid("invalid related id")
		}
		unique[id] = struct{}{}
	}
	var count int64
	if err := tx.Table(table).Where("tenant_id = ? AND id IN ? AND deleted_at IS NULL", tenant, ids).Count(&count).Error; err != nil {
		return err
	}
	if count != int64(len(unique)) {
		return apperror.Invalid("one or more related records do not exist")
	}
	return nil
}
