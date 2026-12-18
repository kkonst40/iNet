package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	rateLimitRejectedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "rate_limit_rejected_total",
		Help: "Total number of requests rejected by rate limiting.",
	}, []string{"scope", "class"})

	rateLimitStoreErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "rate_limit_store_errors_total",
		Help: "Total number of rate limiter storage errors.",
	}, []string{"store", "operation"})
)

func init() {
	registry.MustRegister(rateLimitRejectedTotal, rateLimitStoreErrorsTotal)
}

// IncRateLimitRejected counts a request rejected by rate limiting.
func IncRateLimitRejected(scope, class string) {
	rateLimitRejectedTotal.WithLabelValues(scope, class).Inc()
}

// IncRateLimitStoreError counts a rate limiter storage error.
func IncRateLimitStoreError(operation string) {
	rateLimitStoreErrorsTotal.WithLabelValues("redis", operation).Inc()
}
