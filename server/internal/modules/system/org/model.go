package org

import "time"

// Org is one node of the organization tree aggregate.
type Org struct {
	ID        int64
	TenantID  int64
	ParentID  *int64
	Name      string
	Code      string
	Sort      int
	Status    string
	Children  []Org
	CreatedBy int64
	UpdatedBy int64
	CreatedAt time.Time
	UpdatedAt time.Time
}
