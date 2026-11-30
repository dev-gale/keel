package dictionary

import (
	"strings"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

type typeListQuery struct {
	Keyword string
	Code    string
	Name    string
	Status  string
}

func (q typeListQuery) Validate() error {
	return validate.OptionalStatus(q.Status)
}

// TypeInput is the create/update payload for a dictionary type.
type TypeInput struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Validate trims and validates the payload in place.
func (in *TypeInput) Validate() error {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	if err := validate.Required(in.Code, "code"); err != nil {
		return err
	}
	if err := validate.MaxLen(in.Code, 100, "code"); err != nil {
		return err
	}
	if err := validate.Required(in.Name, "name"); err != nil {
		return err
	}
	if err := validate.MaxLen(in.Name, 100, "name"); err != nil {
		return err
	}
	if in.Status == "" {
		in.Status = validate.StatusEnabled
	}
	return validate.Status(in.Status)
}

// ItemInput is the create/update payload for a dictionary item.
type ItemInput struct {
	DictTypeID int64  `json:"dict_type_id"`
	Label      string `json:"label"`
	Value      string `json:"value"`
	Color      string `json:"color"`
	Sort       int    `json:"sort"`
	Status     string `json:"status"`
}

// Validate trims and validates the payload in place.
func (in *ItemInput) Validate() error {
	in.Label = strings.TrimSpace(in.Label)
	in.Value = strings.TrimSpace(in.Value)
	in.Color = strings.TrimSpace(in.Color)
	if in.DictTypeID < 1 {
		return apperror.Invalid("dict_type_id is required")
	}
	if err := validate.Required(in.Label, "label"); err != nil {
		return err
	}
	if err := validate.MaxLen(in.Label, 100, "label"); err != nil {
		return err
	}
	if err := validate.Required(in.Value, "value"); err != nil {
		return err
	}
	if err := validate.MaxLen(in.Value, 100, "value"); err != nil {
		return err
	}
	if err := validate.MaxLen(in.Color, 32, "color"); err != nil {
		return err
	}
	if in.Status == "" {
		in.Status = validate.StatusEnabled
	}
	return validate.Status(in.Status)
}

type byCodeQuery struct {
	BypassCache string
}

func (q byCodeQuery) Validate() error {
	switch q.BypassCache {
	case "", "true", "false":
		return nil
	default:
		return apperror.Invalid("bypass_cache must be true or false")
	}
}

// TypeView is the API projection of a dictionary type.
type TypeView struct {
	ID        int64  `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// ItemView is the API projection of a dictionary item.
type ItemView struct {
	ID         int64  `json:"id"`
	DictTypeID int64  `json:"dict_type_id"`
	Label      string `json:"label"`
	Value      string `json:"value"`
	Color      string `json:"color"`
	Sort       int    `json:"sort"`
	Status     string `json:"status"`
}

// IDView is returned by create endpoints.
type IDView struct {
	ID int64 `json:"id"`
}
