package position

import "time"

// Position is the job title aggregate root.
type Position struct {
	ID        int64
	TenantID  int64
	Code      string
	Name      string
	Sort      int
	Status    string
	CreatedBy int64
	UpdatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Filter narrows the position listing query.
type Filter struct {
	Status   string
	TenantID int64
	Keyword  string
	Page     int
	PageSize int
}

// Page carries one page of positions.
type Page struct {
	Items []Position
	Total int64
}
