package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	s3OperationsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "s3_operations_total",
		Help: "Total number of S3/MinIO operations.",
	}, []string{"op", "result"})

	s3OperationDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "s3_operation_duration_seconds",
		Help:    "S3/MinIO operation duration in seconds.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	}, []string{"op"})
)

func init() {
	registry.MustRegister(s3OperationsTotal, s3OperationDuration)
}

// ObserveS3Operation records one S3/MinIO operation outcome and duration.
func ObserveS3Operation(op string, err error, duration time.Duration) {
	result := "ok"
	if err != nil {
		result = "error"
	}

	s3OperationsTotal.WithLabelValues(op, result).Inc()
	s3OperationDuration.WithLabelValues(op).Observe(duration.Seconds())
}
