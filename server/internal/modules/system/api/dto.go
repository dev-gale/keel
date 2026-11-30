package api

import (
	"strings"
	"time"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

type listQuery struct {
	Keyword string
	Method  string
	Status  string
}

func (q listQuery) Validate() error {
	return validate.OptionalStatus(q.Status)
}

// APIInput is the create/update payload for a catalogued endpoint.
type APIInput struct {
	Method    string `json:"method"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	GroupName string `json:"group_name"`
	Status    string `json:"status"`
}

// Normalize trims, normalises and validates the payload in place.
func (in *APIInput) Normalize() error {
	// The legacy contract rejected missing required fields while decoding the
	// body, so an absent method, path or name still yields the same response.
	if in.Method == "" || in.Path == "" || in.Name == "" {
		return apperror.Invalid("invalid request body")
	}
	in.Method = strings.ToUpper(strings.TrimSpace(in.Method))
	in.Path = strings.TrimSpace(in.Path)
	in.Name = strings.TrimSpace(in.Name)
	switch in.Method {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
	default:
		return apperror.Invalid("invalid HTTP method")
	}
	if in.Name == "" || !strings.HasPrefix(in.Path, "/api/v1/") {
		return apperror.Invalid("API path must start with /api/v1/ and name is required")
	}
	if in.Status == "" {
		in.Status = validate.StatusEnabled
	}
	return validate.Status(in.Status)
}

// View is the API projection of a catalogued endpoint.
type View struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	CreatedBy int64     `json:"created_by"`
	UpdatedBy int64     `json:"updated_by"`
	Method    string    `json:"method"`
	Path      string    `json:"path"`
	Name      string    `json:"name"`
	GroupName string    `json:"group_name"`
	Status    string    `json:"status"`
}

// IDView is returned by the create endpoint.
type IDView struct {
	ID int64 `json:"id"`
}
