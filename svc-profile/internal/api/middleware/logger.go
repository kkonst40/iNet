package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"
	"uuid"

	"github.com/kkonst40/svc-profile/internal/api/requestinfo"
	"github.com/kkonst40/svc-profile/internal/observability/logger"
)

func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := requestIDForRequest(r)

		ctx := logger.ContextWithRequestID(r.Context(), requestID)
		info := requestinfo.New(requestID)
		ctx = requestinfo.WithContext(ctx, info)
		r = r.WithContext(ctx)

		w.Header().Set("X-Request-ID", requestID.String())

		slog.DebugContext(ctx, "http_request_started", "method", r.Method, "path", r.URL.Path)

		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w}

		defer func() {
			status := recorder.Status()
			if status == 0 {
				status = http.StatusOK
			}

			writeAccessLog(ctx, r, recorder, info, start, status)
		}()

		next.ServeHTTP(recorder, r)
	})
}

func writeAccessLog(
	ctx context.Context,
	r *http.Request,
	recorder *statusRecorder,
	info *requestinfo.Info,
	start time.Time,
	status int,
) {
	route := r.Pattern
	if route == "" {
		route = "unmatched"
	}

	attrs := []slog.Attr{
		slog.String("method", r.Method),
		slog.String("route", route),
		slog.Int("status", status),
		slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000),
		slog.Int("bytes", recorder.Bytes()),
	}

	if userID := info.UserID(); userID != "" {
		attrs = append(attrs, slog.String("user_id", userID))
	}

	errorKind, err := info.Error()
	if errorKind != "" {
		attrs = append(attrs, slog.String("error_kind", errorKind))
	}

	if status >= http.StatusInternalServerError {
		errorType := "unknown"
		if err != nil {
			errorType = fmt.Sprintf("%T", err)
			attrs = append(attrs, slog.String("error", err.Error()))
		}

		attrs = append(attrs, slog.String("error_type", errorType))
	}

	if scope, class, clientIP, limit, ok := info.RateLimit(); ok {
		attrs = append(
			attrs,
			slog.String("rate_limit_scope", scope),
			slog.String("rate_limit_class", class),
			slog.String("client_ip", clientIP),
			slog.Float64("limit", limit),
		)
	}

	slog.LogAttrs(ctx, accessLevel(status), "http_request", attrs...)
}

func accessLevel(status int) slog.Level {
	switch {
	case status >= http.StatusInternalServerError:
		return slog.LevelError
	case status == http.StatusTooManyRequests:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}

func requestIDForRequest(r *http.Request) uuid.UUID {
	if rawRequestID := r.Header.Get("X-Request-ID"); rawRequestID != "" {
		requestID, err := uuid.Parse(rawRequestID)
		if err == nil && requestID != uuid.Nil() {
			return requestID
		}
	}

	return uuid.NewV7()
}
