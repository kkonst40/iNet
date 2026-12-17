package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	authAttemptsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "sso_auth_attempts_total",
		Help: "Total number of authentication attempts.",
	}, []string{"action", "result"})

	passwordHashDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "sso_password_hash_duration_seconds",
		Help:    "Duration of password hashing and verification in seconds.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10},
	}, []string{"op"})
)

func init() {
	registry.MustRegister(authAttemptsTotal, passwordHashDuration)
}

// ObserveAuthAttempt records one authentication attempt outcome.
func ObserveAuthAttempt(action, result string) {
	authAttemptsTotal.WithLabelValues(action, result).Inc()
}

// ObservePasswordHash records the duration of a password hash or verify call.
func ObservePasswordHash(op string, duration time.Duration) {
	passwordHashDuration.WithLabelValues(op).Observe(duration.Seconds())
}
