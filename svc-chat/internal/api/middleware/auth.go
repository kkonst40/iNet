package middleware

import (
	"fmt"
	"net/http"
	"strings"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/api/handler"
	"github.com/kkonst40/svc-chat/internal/api/requestinfo"
	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/service/auth"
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

			userID, err := validator.ValidateToken(tokenString)
			if err != nil {
				handler.WriteError(ctx, w, fmt.Errorf("%w: token validation error: %w", errs.ErrUnauthorized, err))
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

// TicketAuth authenticates a WebSocket handshake by the one-time ticket in
// the query string. The ticket is consumed on success, so it cannot be
// replayed.
func TicketAuth(tickets *auth.TicketStore) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()

			userID, err := tickets.Consume(ctx, r.URL.Query().Get("ticket"))
			if err != nil {
				handler.WriteError(ctx, w, fmt.Errorf("%w: %w", errs.ErrUnauthorized, err))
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

func DummyAuthQ(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userIDString := r.URL.Query().Get("userId")
		userID, err := uuid.Parse(userIDString)
		if err != nil {
			handler.WriteError(r.Context(), w, errs.ErrUnauthorized)
		}

		ctx := auth.ContextWithUserID(r.Context(), userID)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func DummyAuthH(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		userIDString := r.Header.Get("UserID")
		userID, err := uuid.Parse(userIDString)
		if err != nil {
			handler.WriteError(r.Context(), w, errs.ErrUnauthorized)
		}

		ctx := auth.ContextWithUserID(r.Context(), userID)

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
