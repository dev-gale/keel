package auth

import (
	"errors"

	"keel/server/internal/platform/auth/mfa"
	"keel/server/internal/platform/auth/session"
)

// Login and credential sentinels.
var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrLoginRateLimited   = errors.New("login rate limited")
	ErrCaptchaInvalid     = errors.New("captcha invalid")
)

// Session sentinels are aliases of the session sub-package values so callers
// keep matching them with errors.Is.
var (
	ErrAccountDisabled = session.ErrAccountDisabled
	ErrRefreshInvalid  = session.ErrRefreshInvalid
	ErrRefreshReplay   = session.ErrRefreshReplay
	ErrSessionRevoked  = session.ErrSessionRevoked
	ErrTokenExpired    = session.ErrTokenExpired
)

// MFA sentinels are aliases of the mfa sub-package values.
var (
	ErrMFAChallengeInvalid = mfa.ErrChallengeInvalid
	ErrMFACodeInvalid      = mfa.ErrCodeInvalid
	ErrMFAAlreadyEnabled   = mfa.ErrAlreadyEnabled
	ErrMFANotEnabled       = mfa.ErrNotEnabled
	ErrMFARateLimited      = mfa.ErrRateLimited
)
