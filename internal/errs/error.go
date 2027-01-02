package errs

import (
	"errors"
	"net/http"
)

var (
	ErrBadRequest      = errors.New("bad request")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrForbidden       = errors.New("forbidden")
	ErrNotFound        = errors.New("not found")
	ErrConflict        = errors.New("conflict")
	ErrTooManyRequests = errors.New("too many requests")
)

type Error struct {
	HTTPStatus int
	Code       string
	Message    string
	Kind       error
}

func (e *Error) Error() string {
	return e.Message
}

func (e *Error) Unwrap() error {
	return e.Kind
}

func BadRequest(msg string) *Error {
	return &Error{HTTPStatus: http.StatusBadRequest, Code: "bad_request", Message: msg, Kind: ErrBadRequest}
}

func Unauthorized(msg string) *Error {
	return &Error{HTTPStatus: http.StatusUnauthorized, Code: "unauthorized", Message: msg, Kind: ErrUnauthorized}
}

func Forbidden(msg string) *Error {
	return &Error{HTTPStatus: http.StatusForbidden, Code: "forbidden", Message: msg, Kind: ErrForbidden}
}

func NotFound(msg string) *Error {
	return &Error{HTTPStatus: http.StatusNotFound, Code: "not_found", Message: msg, Kind: ErrNotFound}
}

func Conflict(msg string) *Error {
	return &Error{HTTPStatus: http.StatusConflict, Code: "conflict", Message: msg, Kind: ErrConflict}
}

func TooManyRequests(msg string) *Error {
	return &Error{HTTPStatus: http.StatusTooManyRequests, Code: "too_many_requests", Message: msg, Kind: ErrTooManyRequests}
}
