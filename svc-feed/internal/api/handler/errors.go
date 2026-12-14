package handler

import (
	"context"
	"errors"
	"net/http"

	errs "github.com/kkonst40/svc-feed/internal/domain/errors"
)

type errorResponse struct {
	Message string           `json:"message"`
	Errors  []fieldViolation `json:"errors,omitempty"`
}

type fieldViolation struct {
	Field    string `json:"field"`
	Rule     string `json:"rule"`
	Expected string `json:"expected"`
}

type errorClassification struct {
	status  int
	message string
	kind    string
}

// mapError translates a business/domain error into an HTTP status code and a
// response body. Domain errors stay transport-agnostic; HTTP-specific mapping
// lives in the API layer.
func mapError(err error) (int, errorResponse) {
	var validationErr *requestValidationError
	if errors.As(err, &validationErr) {
		status := validationErr.statusCode
		if status == 0 {
			status = http.StatusBadRequest
		}
		message := validationErr.message
		if message == "" {
			message = "request validation failed"
		}
		return status, errorResponse{
			Message: message,
			Errors:  validationErr.violations,
		}
	}

	classification := classifyError(err)
	return classification.status, errorResponse{Message: classification.message}
}

func errorKind(err error) string {
	var validationErr *requestValidationError
	if errors.As(err, &validationErr) && validationErr.statusCode == http.StatusRequestEntityTooLarge {
		return "request_body_too_large"
	}

	return classifyError(err).kind
}

func classifyError(err error) errorClassification {
	if err == nil {
		return errorClassification{}
	}

	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return errorClassification{
			status:  http.StatusGatewayTimeout,
			message: "The request took too long to process",
			kind:    "timeout",
		}

	case errors.Is(err, errs.ErrInternal):
		return errorClassification{
			status:  http.StatusInternalServerError,
			message: "Internal server error",
			kind:    "internal",
		}

	case errors.Is(err, errs.ErrUserNotFound):
		return errorClassification{
			status:  http.StatusNotFound,
			message: "User not found",
			kind:    "user_not_found",
		}

	case errors.Is(err, errs.ErrPostNotFound):
		return errorClassification{
			status:  http.StatusNotFound,
			message: "Post not found",
			kind:    "post_not_found",
		}

	case errors.Is(err, errs.ErrCommentNotFound):
		return errorClassification{
			status:  http.StatusNotFound,
			message: "Comment not found",
			kind:    "comment_not_found",
		}

	case errors.Is(err, errs.ErrInvalidRequest):
		return errorClassification{
			status:  http.StatusBadRequest,
			message: err.Error(),
			kind:    "invalid_request",
		}

	case errors.Is(err, errs.ErrForbidden):
		return errorClassification{
			status:  http.StatusForbidden,
			message: "Access denied",
			kind:    "forbidden",
		}

	case errors.Is(err, errs.ErrConflict):
		return errorClassification{
			status:  http.StatusConflict,
			message: "Conflict",
			kind:    "conflict",
		}

	case errors.Is(err, errs.ErrUnauthorized):
		return errorClassification{
			status:  http.StatusUnauthorized,
			message: "User unauthorized",
			kind:    "unauthorized",
		}

	case errors.Is(err, errs.ErrDatabase):
		return errorClassification{
			status:  http.StatusInternalServerError,
			message: "Internal server error",
			kind:    "database",
		}

	case errors.Is(err, errs.ErrExternalService):
		return errorClassification{
			status:  http.StatusServiceUnavailable,
			message: "External service unavailable",
			kind:    "external_service",
		}

	case errors.Is(err, errs.ErrTooManyRequests):
		return errorClassification{
			status:  http.StatusTooManyRequests,
			message: "Too many requests",
			kind:    "rate_limited",
		}

	default:
		return errorClassification{
			status:  http.StatusInternalServerError,
			message: "Internal server error",
			kind:    "internal",
		}
	}
}
