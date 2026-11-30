// Package auth is the authentication facade. It keeps the historical public
// surface stable while the implementation lives in focused sub-packages:
// token (hashing), session (sessions and refresh), captcha, mfa, oidc and
// platform.
package auth

import (
	"time"

	"keel/server/internal/platform/auth/captcha"
	"keel/server/internal/platform/auth/mfa"
	"keel/server/internal/platform/auth/oidc"
	"keel/server/internal/platform/auth/session"
	tokenpkg "keel/server/internal/platform/auth/token"
)

// DefaultTenantID is the tenant that owns platform administration.
const DefaultTenantID int64 = session.DefaultTenantID

// MFA challenge kinds.
const (
	MFAChallengeVerify = mfa.MFAChallengeVerify
	MFAChallengeEnroll = mfa.MFAChallengeEnroll
)

// Type aliases keep the historical names available to callers and tests.
type (
	AccessTokenInfo    = session.AccessTokenInfo
	UserView           = session.UserView
	MenuNode           = session.MenuNode
	Profile            = session.Profile
	LoginResult        = session.LoginResult
	SessionView        = session.SessionView
	Captcha            = captcha.Captcha
	MFASetup           = mfa.Setup
	MFAChallengeInfo   = mfa.ChallengeInfo
	MFAFactorView      = mfa.FactorView
	MFAIdentityView    = mfa.IdentityView
	SecurityInfo       = mfa.SecurityInfo
	OIDCProviderView   = oidc.ProviderView
	OIDCProvider       = oidc.ProviderView
	OIDCCallbackResult = oidc.CallbackResult
	OIDCService        = oidc.Service
)

// Expired reports whether an absolute expiry instant has already passed.
func Expired(t time.Time) bool { return tokenpkg.Expired(t) }

// oidcState mirrors the pending OIDC authorize payload for callers that decode
// the stored state (notably the integration tests).
type oidcState = oidc.State
