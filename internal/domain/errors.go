package domain

import (
	"errors"
	"net/http"
)

// AppError represents a domain or application error mapped cleanly to HTTP responses.
type AppError struct {
	StatusCode int
	Code       string
	Message    string
	Err        error
}

func (e *AppError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return "internal error"
}

func (e *AppError) Unwrap() error {
	return e.Err
}

func ErrBadRequest(code, msg string) *AppError {
	return &AppError{StatusCode: http.StatusBadRequest, Code: code, Message: msg}
}

func ErrUnauthorized(code, msg string) *AppError {
	return &AppError{StatusCode: http.StatusUnauthorized, Code: code, Message: msg}
}

func ErrForbidden(code, msg string) *AppError {
	return &AppError{StatusCode: http.StatusForbidden, Code: code, Message: msg}
}

func ErrNotFound(code, msg string) *AppError {
	return &AppError{StatusCode: http.StatusNotFound, Code: code, Message: msg}
}

func ErrConflict(code, msg string) *AppError {
	return &AppError{StatusCode: http.StatusConflict, Code: code, Message: msg}
}

func ErrTooManyRequests(code, msg string) *AppError {
	return &AppError{StatusCode: http.StatusTooManyRequests, Code: code, Message: msg}
}

func ErrInternal(msg string, err error) *AppError {
	return &AppError{StatusCode: http.StatusInternalServerError, Code: "INTERNAL_ERROR", Message: msg, Err: err}
}

func AsAppError(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}
