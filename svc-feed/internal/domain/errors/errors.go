package errors

import "errors"

var (
	ErrInternal        = errors.New("internal error")
	ErrUserNotFound    = errors.New("user not found")
	ErrPostNotFound    = errors.New("post not found")
	ErrCommentNotFound = errors.New("comment not found")
	ErrInvalidRequest  = errors.New("invalid request")
	ErrForbidden       = errors.New("access forbidden")
	ErrConflict        = errors.New("conflict")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrDatabase        = errors.New("DB error")
	ErrExternalService = errors.New("external service error")
	ErrTooManyRequests = errors.New("too many requests")
)
