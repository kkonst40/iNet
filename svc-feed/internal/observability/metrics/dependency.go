package metrics

import (
	"context"
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	dependencyRequestsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "dependency_requests_total",
		Help: "Total number of HTTP calls to external services.",
	}, []string{"service", "op", "result"})

	dependencyRequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "dependency_request_duration_seconds",
		Help:    "Duration of HTTP calls to external services in seconds.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	}, []string{"service", "op"})
)

func init() {
	registry.MustRegister(dependencyRequestsTotal, dependencyRequestDuration)
}

// ObserveDependencyRequest records one external HTTP dependency call.
func ObserveDependencyRequest(service, op string, err error, duration time.Duration) {
	result := "ok"
	switch {
	case err == nil:
	case errors.Is(err, context.DeadlineExceeded):
		result = "timeout"
	case errors.Is(err, context.Canceled):
		result = "canceled"
	default:
		result = "error"
	}

	dependencyRequestsTotal.WithLabelValues(service, op, result).Inc()
	dependencyRequestDuration.WithLabelValues(service, op).Observe(duration.Seconds())
}
