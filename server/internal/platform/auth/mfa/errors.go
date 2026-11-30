// Package mfa implements TOTP enrollment, verification, recovery codes and the
// account-level MFA lifecycle.
package mfa

import (
	"errors"
	"time"
)

const (
	MFAChallengeVerify = "verify"
	MFAChallengeEnroll = "enroll"
)

// MaxFailures is the number of failed attempts tolerated per account.
const MaxFailures int64 = 10

// FailureWindow is the sliding window applied to the failure counter.
const FailureWindow = 15 * time.Minute

var (
	ErrChallengeInvalid = errors.New("mfa challenge is invalid or expired")
	ErrCodeInvalid      = errors.New("mfa code is invalid")
	ErrAlreadyEnabled   = errors.New("mfa is already enabled")
	ErrNotEnabled       = errors.New("mfa is not enabled")
	ErrRateLimited      = errors.New("mfa attempts are rate limited")
)
