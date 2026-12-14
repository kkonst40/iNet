package middleware

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/kkonst40/svc-profile/internal/api/handler"
	"github.com/kkonst40/svc-profile/internal/api/requestinfo"
	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
	"github.com/kkonst40/svc-profile/internal/service/auth"
)

// Auth authenticates requests by the access JWT in the Authorization header.
func Auth(validator *auth.TokenValidator) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			tokenString, ok := bearerToken(r.Header.Get("Authorization"))
			if !ok {
				handler.WriteError(ctx, w, fmt.Errorf("%w: token not found", errs.ErrUnauthorized))
				return
			}

			claims, err := validator.ValidateToken(tokenString)
			if err != nil {
				handler.WriteError(ctx, w, fmt.Errorf("%w: token validation error: %w", errs.ErrUnauthorized, err))
				return
			}

			if info := requestinfo.FromContext(ctx); info != nil {
				info.SetUserID(claims.ID)
			}

			ctx = auth.ContextWithUser(ctx, claims.ID, claims.UserName)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// bearerToken extracts the token from an "Authorization: Bearer <token>"
// header value.
func bearerToken(header string) (string, bool) {
	const prefix = "Bearer "

	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}

	token := strings.TrimSpace(header[len(prefix):])
	if token == "" {
		return "", false
	}

	return token, true
}
