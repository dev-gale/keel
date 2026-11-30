package session

import "errors"

var (
	ErrAccountDisabled = errors.New("account disabled")
	ErrRefreshInvalid  = errors.New("refresh token invalid")
	ErrRefreshReplay   = errors.New("refresh token replay")
	ErrSessionRevoked  = errors.New("session revoked")
	ErrTokenExpired    = errors.New("token expired")
)
