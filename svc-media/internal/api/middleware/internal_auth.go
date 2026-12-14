package middleware

import (
	"crypto/subtle"
	"net/http"

	"github.com/kkonst40/svc-media/internal/api/handler"
	errs "github.com/kkonst40/svc-media/internal/domain/errors"
)

// InternalAuth protects service-to-service endpoints. These routes are not
// exposed by nginx; the token is an additional defense in depth.
func InternalAuth(token string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			provided := r.Header.Get("X-Internal-Token")
			if token == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(token)) != 1 {
				handler.WriteError(r.Context(), w, errs.ErrUnauthorized)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
