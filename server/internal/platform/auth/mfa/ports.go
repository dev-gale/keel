package mfa

import (
	"context"

	model "keel/server/internal/persistence"
	"keel/server/internal/platform/auth/session"
)

// SessionIssuer mints the session that follows a successful MFA step. It is
// implemented by session.Service and wired by the auth facade.
type SessionIssuer interface {
	IssueAfterMFA(ctx context.Context, user model.User, ip, userAgent, method string) (*session.LoginResult, error)
}

// SessionRevoker drops every session of a user after an MFA lifecycle change.
type SessionRevoker interface {
	RevokeUserSessions(ctx context.Context, userID int64, reason string) (session.RevokeResult, error)
}

// RoleResolver resolves the effective role codes used by MFA policy.
type RoleResolver interface {
	RoleCodes(ctx context.Context, user model.User) ([]string, error)
}

// LoginAuditor records login attempts.
type LoginAuditor interface {
	WriteLoginLog(ctx context.Context, tenantID int64, username string, success bool, reason, ip, ua string, sessionID *int64)
}

// LoginCounter tracks per IP and per account login failures.
type LoginCounter interface {
	RecordFailure(ctx context.Context, ip, username string)
}

// VerifyPasswordFunc re-checks a user's password before a sensitive change.
type VerifyPasswordFunc func(password, encoded string) bool
