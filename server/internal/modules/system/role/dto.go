package role

import (
	"strings"
	"time"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

// Input is the create/update payload for a role.
type Input struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Status    string  `json:"status"`
	DataScope string  `json:"data_scope"`
	MenuIDs   []int64 `json:"menu_ids"`
	OrgIDs    []int64 `json:"org_ids"`
}

// Normalize trims and validates the payload in place.
//
// The code is deliberately left untrimmed: the stored code pattern has always
// been matched against the raw value, so surrounding spaces must keep failing.
func (in *Input) Normalize() error {
	if in.Code == "" || in.Name == "" {
		return apperror.Invalid("invalid request body")
	}
	in.Name = strings.TrimSpace(in.Name)
	return nil
}

// MenuIDsInput is the menu grant payload.
type MenuIDsInput struct {
	MenuIDs []int64 `json:"menu_ids"`
}

type StatusInput struct {
	Status string `json:"status"`
}

func (in StatusInput) Validate() error {
	return validate.Status(in.Status)
}

// View is the API projection of a role.
type View struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedBy int64     `json:"created_by"`
	UpdatedBy int64     `json:"updated_by"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	DataScope string    `json:"data_scope"`
	Status    string    `json:"status"`
	UserCount int64     `json:"user_count"`
	MenuIDs   []int64   `json:"menu_ids,omitempty"`
	OrgIDs    []int64   `json:"org_ids,omitempty"`
}

// IDView is returned by create endpoints.
type IDView struct {
	ID int64 `json:"id"`
}
