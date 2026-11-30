package org

import (
	"regexp"
	"strings"
	"time"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

// codePattern mirrors the business code shape enforced for organizations.
var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_:.-]{1,99}$`)

// Input is the create/update payload for an organization.
type Input struct {
	ParentID *int64 `json:"parent_id"`
	Name     string `json:"name"`
	Code     string `json:"code"`
	Sort     int    `json:"sort"`
	Status   string `json:"status"`
}

// Normalize reproduces the legacy body decoding contract: a payload without a
// code or name is rejected as an undecodable body, and the name is trimmed
// while the code is kept verbatim for the pattern check.
func (in *Input) Normalize() error {
	if in.Code == "" || in.Name == "" {
		return apperror.Invalid("invalid request body")
	}
	in.Name = strings.TrimSpace(in.Name)
	return nil
}

// Validate checks the code shape and lifecycle status in place.
func (in *Input) Validate() error {
	if !codePattern.MatchString(in.Code) || in.Name == "" {
		return apperror.Invalid("invalid organization code or name")
	}
	if in.Status == "" {
		in.Status = validate.StatusEnabled
	}
	return validate.Status(in.Status)
}

// View is the API projection of one organization node.
type View struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedBy int64     `json:"created_by"`
	UpdatedBy int64     `json:"updated_by"`
	ParentID  *int64    `json:"parent_id"`
	Name      string    `json:"name"`
	Code      string    `json:"code"`
	Sort      int       `json:"sort"`
	Status    string    `json:"status"`
	Children  []View    `json:"children,omitempty"`
}

// IDView is returned by create endpoints.
type IDView struct {
	ID int64 `json:"id"`
}
