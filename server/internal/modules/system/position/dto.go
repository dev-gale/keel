package position

import (
	"regexp"
	"strings"
	"time"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

type listQuery struct {
	Keyword string
	Status  string
}

func (q listQuery) Validate() error {
	return validate.OptionalStatus(q.Status)
}

// codePattern mirrors the business code shape enforced for positions.
var codePattern = regexp.MustCompile(`^[a-z][a-z0-9_:.-]{1,99}$`)

// Input is the create/update payload for a position.
type Input struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Sort   int    `json:"sort"`
	Status string `json:"status"`
}

// Normalize reproduces the legacy body decoding contract: a payload without a
// code or name is rejected as an undecodable body, then both fields are
// trimmed before the pattern check.
func (in *Input) Normalize() error {
	if in.Code == "" || in.Name == "" {
		return apperror.Invalid("invalid request body")
	}
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	return nil
}

// Validate checks the code shape and lifecycle status in place.
func (in *Input) Validate() error {
	if !codePattern.MatchString(in.Code) || in.Name == "" {
		return apperror.Invalid("invalid position code or name")
	}
	if in.Status == "" {
		in.Status = validate.StatusEnabled
	}
	return validate.Status(in.Status)
}

// View is the API projection of a position.
type View struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedBy int64     `json:"created_by"`
	UpdatedBy int64     `json:"updated_by"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Sort      int       `json:"sort"`
	Status    string    `json:"status"`
}

// IDView is returned by create endpoints.
type IDView struct {
	ID int64 `json:"id"`
}
