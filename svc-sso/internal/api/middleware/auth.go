package middleware

import (
	"errors"
	"net/http"
	"strings"

	"github.com/kkonst40/svc-sso/internal/api/requestinfo"
	"github.com/kkonst40/svc-sso/internal/service/auth"
)

// Auth authenticates requests by the access JWT in the Authorization header.
func Auth(jwtProvider *auth.JWTProvider) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			tokenString, ok := bearerToken(r.Header.Get("Authorization"))
			if !ok {
				if info := requestinfo.FromContext(ctx); info != nil {
					info.SetError("unauthorized", errors.New("token not found"))
				}
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			userID, err := jwtProvider.ValidateToken(tokenString)
			if err != nil {
				if info := requestinfo.FromContext(ctx); info != nil {
					info.SetError("unauthorized", err)
				}
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}

			if info := requestinfo.FromContext(ctx); info != nil {
				info.SetUserID(userID)
			}

			ctx = auth.ContextWithUserID(ctx, userID)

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
