package persistence

import (
	"time"

	"gorm.io/gorm"
)

type Base struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AuditBase struct {
	Base
	TenantID  int64 `json:"-"`
	CreatedBy int64 `json:"created_by"`
	UpdatedBy int64 `json:"updated_by"`
}

type SoftAuditBase struct {
	AuditBase
	DeletedAt gorm.DeletedAt `gorm:"index" json:"-"`
}
