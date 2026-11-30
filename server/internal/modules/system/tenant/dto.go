package tenant

import (
	"strings"
	"time"

	"keel/server/internal/shared/apperror"
	"keel/server/internal/shared/validate"
)

// PackageInput is the create/update payload for a tenant plan.
type PackageInput struct {
	Name       string `json:"name"`
	Code       string `json:"code"`
	LimitsJSON string `json:"limits_json"`
	Status     string `json:"status"`
}

// Normalize trims and validates the payload in place.
func (in *PackageInput) Normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Code = strings.TrimSpace(in.Code)
	in.LimitsJSON = strings.TrimSpace(in.LimitsJSON)
	if err := validate.Required(in.Name, "name"); err != nil {
		return err
	}
	if err := validate.Code(in.Code, "code"); err != nil {
		return err
	}
	if in.LimitsJSON == "" {
		in.LimitsJSON = "{}"
	}
	if err := validate.MaxLen(in.LimitsJSON, 4096, "limits_json"); err != nil {
		return err
	}
	if in.Status == "" {
		in.Status = validate.StatusEnabled
	}
	return validate.Status(in.Status)
}

// TenantInput is the update payload for an existing tenant.
type TenantInput struct {
	Name      string     `json:"name"`
	PackageID *int64     `json:"package_id"`
	Status    string     `json:"status"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// Normalize trims and validates the payload in place.
func (in *TenantInput) Normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if err := validate.Required(in.Name, "name"); err != nil {
		return apperror.Invalid("tenant name is required")
	}
	if in.Status == "" {
		in.Status = validate.StatusEnabled
	}
	return validate.Status(in.Status)
}

// CreateInput is the platform provisioning payload.
type CreateInput struct {
	Name          string     `json:"name"`
	Code          string     `json:"code"`
	PackageID     *int64     `json:"package_id"`
	ExpiresAt     *time.Time `json:"expires_at"`
	OrgName       string     `json:"org_name"`
	AdminUsername string     `json:"admin_username"`
	AdminPassword string     `json:"admin_password"`
	AdminNickname string     `json:"admin_nickname"`
}

// Normalize lower-cases codes/usernames and validates every provisioning field.
func (in *CreateInput) Normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Code = strings.ToLower(strings.TrimSpace(in.Code))
	in.AdminUsername = strings.ToLower(strings.TrimSpace(in.AdminUsername))
	in.OrgName = strings.TrimSpace(in.OrgName)
	in.AdminNickname = strings.TrimSpace(in.AdminNickname)
	if in.OrgName == "" {
		in.OrgName = "总部"
	}
	if err := validate.Required(in.Name, "name"); err != nil {
		return apperror.Invalid("invalid tenant name or code")
	}
	if err := validate.Code(in.Code, "code"); err != nil {
		return apperror.Invalid("invalid tenant name or code")
	}
	if err := validate.Username(in.AdminUsername); err != nil {
		return apperror.Invalid("invalid administrator username")
	}
	return nil
}

// PackageView is the API projection of a tenant plan.
type PackageView struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Code       string `json:"code"`
	LimitsJSON string `json:"limits_json"`
	Status     string `json:"status"`
}

// TenantView is the API projection of a tenant.
type TenantView struct {
	ID        int64   `json:"id"`
	Name      string  `json:"name"`
	Code      string  `json:"code"`
	PackageID *int64  `json:"package_id"`
	Status    string  `json:"status"`
	ExpiresAt *string `json:"expires_at"`
}

// CreateView is returned after provisioning.
type CreateView struct {
	ID            int64  `json:"id"`
	Code          string `json:"code"`
	AdminUsername string `json:"admin_username"`
}

// IDView is returned by create endpoints.
type IDView struct {
	ID int64 `json:"id"`
}
