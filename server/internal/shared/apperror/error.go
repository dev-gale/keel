package apperror

import (
	"errors"
	"fmt"
	"net/http"
)

const (
	CodeOK               = 0
	CodeInvalidArgument  = 40000
	CodeUnauthorized     = 40100
	CodeLoginFailed      = 40101
	CodeTokenInvalid     = 40102
	CodeTokenExpired     = 40103
	CodeSessionRevoked   = 40104
	CodeForbidden        = 40300
	CodeNotFound         = 40400
	CodeConflict         = 40900
	CodeLastLoginMethod  = 40901
	CodeTooManyRequests  = 42900
	CodeInternal         = 50000
	CodeMFAConfirmFailed = 50001
	CodeUnavailable      = 50300
)

type Error struct {
	Code       int
	HTTPStatus int
	Message    string
	Err        error
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.Err }

func New(code, status int, message string) *Error {
	return &Error{Code: code, HTTPStatus: status, Message: message}
}

func Wrap(code, status int, message string, err error) *Error {
	return &Error{Code: code, HTTPStatus: status, Message: message, Err: err}
}

func Invalid(message string) *Error {
	return New(CodeInvalidArgument, http.StatusBadRequest, message)
}

func Unauthorized(message string) *Error {
	return New(CodeUnauthorized, http.StatusUnauthorized, message)
}

func Forbidden(message string) *Error {
	return New(CodeForbidden, http.StatusForbidden, message)
}

func NotFound(message string) *Error {
	return New(CodeNotFound, http.StatusNotFound, message)
}

func Conflict(message string) *Error {
	return New(CodeConflict, http.StatusConflict, message)
}

func Internal(err error) *Error {
	return Wrap(CodeInternal, http.StatusInternalServerError, "internal server error", err)
}

func As(err error) *Error {
	var appErr *Error
	if errors.As(err, &appErr) {
		return appErr
	}
	return Internal(err)
}
