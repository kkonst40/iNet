// Package metrics defines Prometheus metrics and helpers for svc-feed.
package metrics

import (
	"net/http"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/kkonst40/svc-feed/internal/observability/logger"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const serviceName = "svc-feed"

var fastLatencyBuckets = []float64{
	0.001, 0.0025, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5,
}

var registry = prometheus.NewRegistry()

var (
	buildInfo = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "build_info",
		Help: "Build information about the service.",
	}, []string{"service", "version"})

	httpRequestsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Total number of HTTP requests processed.",
	}, []string{"method", "route", "status"})

	httpRequestDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "HTTP request duration in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method", "route"})

	httpInFlightRequests = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "http_in_flight_requests",
		Help: "Number of HTTP requests currently being processed.",
	})

	httpPanicsRecovered = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "http_panics_recovered_total",
		Help: "Total number of panics recovered by the HTTP recovery middleware.",
	})
)

func init() {
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		buildInfo,
		httpRequestsTotal,
		httpRequestDuration,
		httpInFlightRequests,
		httpPanicsRecovered,
	)
	buildInfo.WithLabelValues(serviceName, buildVersion()).Set(1)
}

// Handler returns the HTTP handler exposing all registered metrics.
func Handler() http.Handler {
	return promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
}

// NewServer creates a separate HTTP server that serves /metrics on addr.
func NewServer(addr string) *http.Server {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", Handler())

	return &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
}

// Registry returns the application metrics registry.
func Registry() *prometheus.Registry {
	return registry
}

// ObserveHTTPRequest counts one finished HTTP request.
func ObserveHTTPRequest(method, route string, status int) {
	httpRequestsTotal.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
}

// ObserveHTTPRequestDuration records the duration of a finished HTTP request.
func ObserveHTTPRequestDuration(method, route string, duration time.Duration) {
	httpRequestDuration.WithLabelValues(method, route).Observe(duration.Seconds())
}

// HTTPInFlightInc increments the in-flight HTTP request gauge.
func HTTPInFlightInc() {
	httpInFlightRequests.Inc()
}

// HTTPInFlightDec decrements the in-flight HTTP request gauge.
func HTTPInFlightDec() {
	httpInFlightRequests.Dec()
}

// IncHTTPPanicsRecovered counts a panic recovered by the HTTP middleware.
func IncHTTPPanicsRecovered() {
	httpPanicsRecovered.Inc()
}

func buildVersion() string {
	if logger.Version != "" {
		return logger.Version
	}

	if info, ok := debug.ReadBuildInfo(); ok {
		if version := info.Main.Version; version != "" && version != "(devel)" {
			return version
		}
	}

	return "dev"
}

func grpcMethodLabel(method string) string {
	return strings.TrimPrefix(method, "/")
}
