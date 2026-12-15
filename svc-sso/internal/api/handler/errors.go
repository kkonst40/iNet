package handler

import (
	"errors"
	"net/http"

	errs "github.com/kkonst40/svc-sso/internal/domain/errors"
)

// mapError translates business errors into an HTTP status, client message and
// stable error kind used by structured access logs.
func mapError(err error) (string, int, string) {
	if err == nil {
		return "", http.StatusOK, ""
	}

	switch {
	case errors.Is(err, errs.ErrInvalidCredentials):
		return "Invalid login or password", http.StatusUnauthorized, "invalid_credentials"

	case errors.Is(err, errs.ErrInvalidLogin):
		return "Invalid login", http.StatusUnprocessableEntity, "invalid_login"

	case errors.Is(err, errs.ErrInvalidCurrentPwd):
		return "Invalid current password", http.StatusForbidden, "invalid_current_password"

	case errors.Is(err, errs.ErrInvalidPwd):
		return "Invalid password", http.StatusUnprocessableEntity, "invalid_password"

	case errors.Is(err, errs.ErrUserNotFound):
		return "User not found", http.StatusNotFound, "user_not_found"

	case errors.Is(err, errs.ErrLoginExists):
		return "Login already taken", http.StatusConflict, "login_exists"

	case errors.Is(err, errs.ErrInvalidRefreshToken), errors.Is(err, errs.ErrTokenReuse):
		// The reuse case is mapped to the same message so a caller cannot
		// probe whether a stolen token was ever valid.
		return "Invalid refresh token", http.StatusUnauthorized, "invalid_refresh_token"

	case errors.Is(err, errs.ErrForbidden):
		return "User has no permission", http.StatusForbidden, "forbidden"

	default:
		return "Internal server error", http.StatusInternalServerError, "internal"
	}
}
