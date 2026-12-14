package middleware

import (
	"net/http"

	"github.com/kkonst40/svc-profile/internal/api/handler"
	"github.com/kkonst40/svc-profile/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-profile/internal/api/requestinfo"
	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
)

func LimitRate(limiter *ratelimiter.IPRateLimiter) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := handler.GetRealIP(r)
			if !limiter.GetLimiter(ip).Allow() {
				if info := requestinfo.FromContext(r.Context()); info != nil {
					info.SetRateLimit(handler.GetRemoteIP(r), limiter.Limit())
				}
				handler.WriteError(r.Context(), w, errs.ErrTooManyRequests)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
