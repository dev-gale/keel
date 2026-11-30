package dictionary

import "time"

// Type is the dictionary type aggregate root.
type Type struct {
	ID        int64
	TenantID  int64
	Code      string
	Name      string
	Status    string
	CreatedBy int64
	UpdatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Item is a single option inside a dictionary type.
type Item struct {
	ID         int64
	TenantID   int64
	DictTypeID int64
	Label      string
	Value      string
	Color      string
	Sort       int
	Status     string
	CreatedBy  int64
	UpdatedBy  int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// TypeFilter narrows the type listing query.
type TypeFilter struct {
	Code     string
	Name     string
	Status   string
	TenantID int64
	Keyword  string
	Page     int
	PageSize int
}

// ItemFilter narrows the item listing query.
type ItemFilter struct {
	TenantID   int64
	DictTypeID int64
	Page       int
	PageSize   int
}

// TypePage and ItemPage carry paginated results.
type TypePage struct {
	Items []Type
	Total int64
}

type ItemPage struct {
	Items []Item
	Total int64
}
