package api

import "time"

// API is one catalogued HTTP endpoint that roles may be granted.
type API struct {
	ID        int64
	TenantID  int64
	Method    string
	Path      string
	Name      string
	GroupName string
	Status    string
	CreatedBy int64
	UpdatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Filter narrows the endpoint listing query.
type Filter struct {
	Status   string
	TenantID int64
	Keyword  string
	Method   string
	Page     int
	PageSize int
}

// Page carries a paginated endpoint list.
type Page struct {
	Items []API
	Total int64
}
