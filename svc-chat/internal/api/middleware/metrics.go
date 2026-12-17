package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/kkonst40/svc-chat/internal/observability/metrics"
)

// Metrics records Prometheus HTTP metrics for every request. It must be placed
// inside Recovery: a panic is observed as a 500 response and re-thrown so the
// outer Recovery middleware can log it and write the response. Long-lived
// WebSocket connections (/connect) are not HTTP-instrumented; their lifecycle
// is covered by chat_ws_* metrics.
func Metrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Pattern == "GET /connect" {
			next.ServeHTTP(w, r)
			return
		}

		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w}
		metrics.HTTPInFlightInc()

		defer func() {
			recovered := recover()

			metrics.HTTPInFlightDec()

			status := recorder.Status()
			if recovered != nil {
				status = http.StatusInternalServerError
			} else if status == 0 {
				status = http.StatusOK
			}

			route := metricsRoute(r)
			metrics.ObserveHTTPRequest(r.Method, route, status)
			if route != "/connect" {
				metrics.ObserveHTTPRequestDuration(r.Method, route, time.Since(start))
			}

			if recovered != nil {
				panic(recovered)
			}
		}()

		next.ServeHTTP(recorder, r)
	})
}

func metricsRoute(r *http.Request) string {
	if r.Pattern == "" {
		return "unmatched"
	}

	if _, path, ok := strings.Cut(r.Pattern, " "); ok {
		return path
	}

	return r.Pattern
}
