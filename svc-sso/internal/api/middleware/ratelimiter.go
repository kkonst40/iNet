package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/kkonst40/svc-sso/internal/api/handler"
	"github.com/kkonst40/svc-sso/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-sso/internal/api/requestinfo"
	"github.com/kkonst40/svc-sso/internal/observability/metrics"
	"github.com/kkonst40/svc-sso/internal/service/auth"
)

const (
	rateLimitStoreTimeout = 100 * time.Millisecond
	maxLoginBodyBytes     = 64 << 10
)

var errTooManyRequests = errors.New("too many requests")

// LimitUser enforces a per-user token bucket rule.
func LimitUser(limiter ratelimiter.Limiter, rule ratelimiter.Rule) Middleware {
	return limitRate(limiter, rule, "user", func(r *http.Request) string {
		userID := auth.GetUserID(r.Context())
		if userID == uuid.Nil() {
			return ""
		}
		return userID.String()
	}, false)
}

// LimitIP enforces a per-IP token bucket rule.
func LimitIP(limiter ratelimiter.Limiter, rule ratelimiter.Rule) Middleware {
	return limitRate(limiter, rule, "ip", handler.GetRealIP, true)
}

// LimitLoginKey enforces a token bucket rule per (client IP, login) pair.
// The login is hashed before it becomes part of a Redis key or metric label.
func LimitLoginKey(limiter ratelimiter.Limiter, rule ratelimiter.Rule) Middleware {
	return limitRate(limiter, rule, "auth_login", func(r *http.Request) string {
		return handler.GetRealIP(r) + ":" + loginKeyHash(r)
	}, false)
}

func loginKeyHash(r *http.Request) string {
	var buf []byte
	if r.Body != nil {
		body := r.Body
		if body != nil {
			prefix, err := io.ReadAll(io.LimitReader(body, maxLoginBodyBytes))
			if err == nil {
				buf = prefix
				r.Body = &replayBody{
					Reader: io.MultiReader(bytes.NewReader(prefix), body),
					Closer: body,
				}
			}
		}
	}

	var payload struct {
		Login string `json:"login"`
	}
	if err := json.Unmarshal(buf, &payload); err != nil {
		payload.Login = ""
	}

	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(payload.Login))))
	return hex.EncodeToString(sum[:])
}

type replayBody struct {
	io.Reader
	io.Closer
}

func limitRate(
	limiter ratelimiter.Limiter,
	rule ratelimiter.Rule,
	scope string,
	subject func(*http.Request) string,
	allowAnonymousIP bool,
) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := subject(r)
			if key == "" && !allowAnonymousIP {
				slog.WarnContext(r.Context(), "rate_limit_subject_missing", "scope", scope, "class", rule.Class)
				next.ServeHTTP(w, r)
				return
			}

			ctx, cancel := context.WithTimeout(r.Context(), rateLimitStoreTimeout)
			decision, err := limiter.Allow(ctx, scope, key, rule)
			cancel()
			if err != nil {
				metrics.IncRateLimitStoreError("allow")
				slog.WarnContext(
					r.Context(),
					"rate_limit_store_error",
					"scope", scope,
					"class", rule.Class,
					"error", err,
				)
				next.ServeHTTP(w, r)
				return
			}

			writeRateLimitHeaders(w, decision)
			if !decision.Allowed {
				if info := requestinfo.FromContext(r.Context()); info != nil {
					info.SetRateLimit(scope, rule.Class, handler.GetRealIP(r), rule.Rate)
				}
				metrics.IncRateLimitRejected(scope, rule.Class)
				retryAfter := durationSeconds(decision.RetryAfter)
				if retryAfter < 1 {
					retryAfter = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
				handler.WriteError(
					r.Context(),
					w,
					http.StatusTooManyRequests,
					"Too many requests",
					"rate_limited",
					errTooManyRequests,
				)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func writeRateLimitHeaders(w http.ResponseWriter, decision ratelimiter.Decision) {
	w.Header().Set("RateLimit-Limit", strconv.Itoa(decision.Limit))
	w.Header().Set("RateLimit-Remaining", strconv.Itoa(decision.Remaining))
	w.Header().Set("RateLimit-Reset", strconv.Itoa(durationSeconds(decision.Reset)))
}

func durationSeconds(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	return int(math.Ceil(d.Seconds()))
}
