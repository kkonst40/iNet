package errors

import "errors"

var (
	ErrInternal             = errors.New("internal error")
	ErrProfileNotFound      = errors.New("profile not found")
	ErrAvatarNotFound       = errors.New("avatar not found")
	ErrUserNotFound         = errors.New("user not found")
	ErrInvalidRequest       = errors.New("invalid request")
	ErrForbidden            = errors.New("access forbidden")
	ErrUnauthorized         = errors.New("unauthorized")
	ErrDatabase             = errors.New("DB error")
	ErrExternalService      = errors.New("external service error")
	ErrPhotoTooLarge        = errors.New("photo too large")
	ErrUnsupportedPhotoType = errors.New("unsupported photo type")
	ErrInvalidImage         = errors.New("invalid image")
	ErrImageTooLarge        = errors.New("image dimensions too large")
	ErrTooManyRequests      = errors.New("too many requests")
)
