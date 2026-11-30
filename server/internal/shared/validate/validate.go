// Package validate centralises the hand-written validation rules used by DTOs.
//
// Struct-tag validation is deliberately not used: DTOs expose explicit
// Validate methods so that decoding and validation stay separate and no
// reflection-based validator runs on the request path.
package validate

import (
	"regexp"
	"strings"

	"keel/server/internal/shared/apperror"
)

var (
	usernamePattern = regexp.MustCompile(`^[a-zA-Z0-9_.-]{3,64}$`)
	codePattern     = regexp.MustCompile(`^[a-z][a-z0-9_:.-]{1,99}$`)
	emailPattern    = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	phonePattern    = regexp.MustCompile(`^[0-9+\-() ]{0,32}$`)
)

const (
	StatusEnabled  = "enabled"
	StatusDisabled = "disabled"
)

// Required checks that a trimmed value is not empty.
func Required(value, field string) error {
	if strings.TrimSpace(value) == "" {
		return apperror.Invalid(field + " is required")
	}
	return nil
}

// MaxLen checks the rune-independent byte length upper bound.
func MaxLen(value string, limit int, field string) error {
	if len(value) > limit {
		return apperror.Invalid(field + " is too long")
	}
	return nil
}

// Username validates the account name format.
func Username(value string) error {
	if !usernamePattern.MatchString(value) {
		return apperror.Invalid("username must be 3-64 characters of letters, digits, underscore, dot or dash")
	}
	return nil
}

// Code validates lower-case business codes.
func Code(value, field string) error {
	if !codePattern.MatchString(value) {
		return apperror.Invalid(field + " must start with a lower-case letter and contain lower-case letters, digits, colon, dot, underscore or dash")
	}
	return nil
}

// Email accepts empty values and otherwise requires a basic address shape.
func Email(value string) error {
	if value == "" {
		return nil
	}
	if !emailPattern.MatchString(value) {
		return apperror.Invalid("email format is invalid")
	}
	return nil
}

// Phone accepts empty values and otherwise requires digits and separators only.
func Phone(value string) error {
	if !phonePattern.MatchString(value) {
		return apperror.Invalid("phone format is invalid")
	}
	return nil
}

// Status accepts the two lifecycle states used across the system.
func Status(value string) error {
	if value != StatusEnabled && value != StatusDisabled {
		return apperror.Invalid("status must be enabled or disabled")
	}
	return nil
}

// OptionalStatus treats an empty list filter as omitted.
func OptionalStatus(value string) error {
	if value == "" {
		return nil
	}
	return Status(value)
}

// OneOf reports whether value is present in allowed.
func OneOf(value, field string, allowed ...string) error {
	for _, candidate := range allowed {
		if value == candidate {
			return nil
		}
	}
	return apperror.Invalid(field + " has an unsupported value")
}

// IDs rejects negative or zero identifiers and duplicates.
func IDs(ids []int64, field string) error {
	seen := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		if id < 1 {
			return apperror.Invalid("invalid " + field)
		}
		if _, ok := seen[id]; ok {
			return apperror.Invalid("duplicate " + field)
		}
		seen[id] = struct{}{}
	}
	return nil
}

// MinPassword enforces the 12 character floor used by authentication flows.
func MinPassword(value string) error {
	if len(value) < 12 {
		return apperror.Invalid("password must be at least 12 characters")
	}
	return nil
}
