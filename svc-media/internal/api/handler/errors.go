package handler

import (
	"context"
	"errors"
	"net/http"

	errs "github.com/kkonst40/svc-media/internal/domain/errors"
)

func mapError(err error) (int, string) {
	switch {
	case err == nil:
		return http.StatusOK, ""
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, "The request took too long to process"
	case errors.Is(err, errs.ErrUnauthorized):
		return http.StatusUnauthorized, "User unauthorized"
	case errors.Is(err, errs.ErrForbidden):
		return http.StatusForbidden, "Access denied"
	case errors.Is(err, errs.ErrMediaNotFound):
		return http.StatusNotFound, "Media not found"
	case errors.Is(err, errs.ErrConflict):
		return http.StatusConflict, "Conflict"
	case errors.Is(err, errs.ErrTooLarge):
		return http.StatusRequestEntityTooLarge, "File too large"
	case errors.Is(err, errs.ErrUnsupportedType):
		return http.StatusUnsupportedMediaType, "Unsupported file type"
	case errors.Is(err, errs.ErrInvalidImage):
		return http.StatusUnprocessableEntity, "Invalid image"
	case errors.Is(err, errs.ErrImageTooLarge):
		return http.StatusUnprocessableEntity, "Image dimensions exceed limits"
	case errors.Is(err, errs.ErrInvalidRequest):
		return http.StatusBadRequest, "Invalid request"
	case errors.Is(err, errs.ErrTooManyRequests):
		return http.StatusTooManyRequests, "Too many requests"
	case errors.Is(err, errs.ErrStorage):
		return http.StatusServiceUnavailable, "Storage unavailable"
	case errors.Is(err, errs.ErrDatabase), errors.Is(err, errs.ErrInternal):
		return http.StatusInternalServerError, "Internal server error"
	default:
		return http.StatusInternalServerError, "Internal server error"
	}
}

func errorKind(err error) string {
	switch {
	case errors.Is(err, errs.ErrUnauthorized):
		return "unauthorized"
	case errors.Is(err, errs.ErrForbidden):
		return "forbidden"
	case errors.Is(err, errs.ErrMediaNotFound):
		return "media_not_found"
	case errors.Is(err, errs.ErrConflict):
		return "conflict"
	case errors.Is(err, errs.ErrTooLarge):
		return "file_too_large"
	case errors.Is(err, errs.ErrUnsupportedType):
		return "unsupported_file_type"
	case errors.Is(err, errs.ErrInvalidImage):
		return "invalid_image"
	case errors.Is(err, errs.ErrImageTooLarge):
		return "image_too_large"
	case errors.Is(err, errs.ErrInvalidRequest):
		return "invalid_request"
	case errors.Is(err, errs.ErrTooManyRequests):
		return "rate_limited"
	case errors.Is(err, errs.ErrStorage):
		return "storage"
	case errors.Is(err, errs.ErrDatabase):
		return "database"
	default:
		return "internal"
	}
}
