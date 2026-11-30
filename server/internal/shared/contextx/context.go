package contextx

import (
	"context"
)

type requestIDKey struct{}
type principalKey struct{}

type Principal struct {
	UserID          int64    `json:"user_id"`
	TenantID        int64    `json:"tenant_id"`
	SessionID       int64    `json:"session_id"`
	Username        string   `json:"username"`
	Nickname        string   `json:"nickname"`
	Roles           []string `json:"roles"`
	IsSuper         bool     `json:"is_super"`
	PlatformSession bool     `json:"platform_session"`
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, principal)
}

func PrincipalFrom(ctx context.Context) (Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(Principal)
	return p, ok
}
