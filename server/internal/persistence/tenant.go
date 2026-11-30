package persistence

import (
	"time"
)

type TenantPackage struct {
	SoftAuditBase
	Name       string `json:"name"`
	Code       string `json:"code"`
	LimitsJSON string `json:"limits_json"`
	Status     string `json:"status"`
}

func (TenantPackage) TableName() string { return "sys_tenant_packages" }

type Tenant struct {
	SoftAuditBase
	Name            string     `json:"name"`
	Code            string     `json:"code"`
	PackageID       *int64     `json:"package_id"`
	Status          string     `json:"status"`
	SecurityVersion int64      `json:"-"`
	ExpiresAt       *time.Time `json:"expires_at"`
}

func (Tenant) TableName() string { return "sys_tenants" }
