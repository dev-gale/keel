package menu

import (
	"strings"
	"time"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

// NodeType values accepted by the menu aggregate.
const (
	TypeDirectory = "directory"
	TypeMenu      = "menu"
	TypeButton    = "button"
)

// MenuInput is the create/update payload for one menu node.
type MenuInput struct {
	ParentID  *int64  `json:"parent_id"`
	Type      string  `json:"type"`
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Path      string  `json:"path"`
	Component string  `json:"component"`
	PermCode  string  `json:"perm_code"`
	Icon      string  `json:"icon"`
	Sort      int     `json:"sort"`
	Visible   *bool   `json:"visible"`
	Status    string  `json:"status"`
	APIIDs    []int64 `json:"api_ids"`
}

// Normalize trims, defaults and validates the payload in place. The order of
// the checks matches the legacy endpoint so error messages stay identical.
func (in *MenuInput) Normalize() error {
	if in.Type == "" || in.Code == "" || in.Name == "" {
		return apperror.Invalid("invalid request body")
	}
	if err := validate.OneOf(in.Type, "menu type", TypeDirectory, TypeMenu, TypeButton); err != nil {
		return apperror.Invalid("menu type must be directory, menu or button")
	}
	if err := validate.Code(in.Code, "menu code"); err != nil {
		return apperror.Invalid("invalid menu code or name")
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return apperror.Invalid("invalid menu code or name")
	}
	if in.Type == TypeMenu && (in.Path == "" || in.Component == "") {
		return apperror.Invalid("menu path and component are required")
	}
	if in.Type == TypeButton && in.PermCode == "" {
		return apperror.Invalid("button permission code is required")
	}
	if in.Status == "" {
		in.Status = validate.StatusEnabled
	}
	return validate.Status(in.Status)
}

// VisibleValue resolves the optional visibility flag, defaulting to visible.
func (in MenuInput) VisibleValue() bool {
	if in.Visible == nil {
		return true
	}
	return *in.Visible
}

// MenuView is the API projection of one menu node.
type MenuView struct {
	ID        int64      `json:"id"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	CreatedBy int64      `json:"created_by"`
	UpdatedBy int64      `json:"updated_by"`
	ParentID  *int64     `json:"parent_id"`
	Type      string     `json:"type"`
	Code      string     `json:"code"`
	Name      string     `json:"name"`
	Path      string     `json:"path"`
	Component string     `json:"component"`
	PermCode  string     `json:"perm_code"`
	Icon      string     `json:"icon"`
	Sort      int        `json:"sort"`
	Visible   bool       `json:"visible"`
	Status    string     `json:"status"`
	APIIDs    []int64    `json:"api_ids"`
	Children  []MenuView `json:"children,omitempty"`
}

// IDView is returned by the create endpoint.
type IDView struct {
	ID int64 `json:"id"`
}
