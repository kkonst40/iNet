package errors

import "errors"

var (
	ErrInvalidRequest  = errors.New("invalid request")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrForbidden       = errors.New("access forbidden")
	ErrMediaNotFound   = errors.New("media not found")
	ErrConflict        = errors.New("conflict")
	ErrTooLarge        = errors.New("file too large")
	ErrUnsupportedType = errors.New("unsupported file type")
	ErrInvalidImage    = errors.New("invalid image")
	ErrImageTooLarge   = errors.New("image dimensions exceed limits")
	ErrDatabase        = errors.New("DB error")
	ErrStorage         = errors.New("storage error")
	ErrInternal        = errors.New("internal error")
	ErrTooManyRequests = errors.New("too many requests")
)
