package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	mediaUploadsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "media_uploads_total",
		Help: "Total number of media upload attempts.",
	}, []string{"purpose", "kind", "result"})

	mediaUploadBytes = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: "media_upload_bytes",
		Help: "Size of successfully uploaded media files in bytes.",
		Buckets: []float64{
			1024, 4096, 16384, 65536, 262144,
			1048576, 2621440, 5242880, 10485760, 16777216,
		},
	}, []string{"purpose", "kind"})

	mediaImageProcessingDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "media_image_processing_duration_seconds",
		Help:    "Duration of image validation and processing in seconds.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	}, []string{"purpose"})

	mediaImageProcessingErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "media_image_processing_errors_total",
		Help: "Total number of image processing failures.",
	}, []string{"purpose", "reason"})

	mediaProcessingInFlight = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "media_processing_in_flight",
		Help: "Number of media uploads currently holding a processing slot.",
	})

	mediaProcessingQueueWait = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "media_processing_queue_wait_seconds",
		Help:    "Time spent waiting for a media processing slot in seconds.",
		Buckets: []float64{0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	}, []string{"purpose"})

	mediaCleanupRunsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "media_cleanup_runs_total",
		Help: "Total number of media cleanup runs.",
	}, []string{"result"})

	mediaCleanupDeletedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "media_cleanup_deleted_total",
		Help: "Total number of expired media assets deleted by cleanup.",
	})

	mediaCleanupDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "media_cleanup_duration_seconds",
		Help:    "Duration of one media cleanup run in seconds.",
		Buckets: []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60},
	})
)

func init() {
	registry.MustRegister(
		mediaUploadsTotal,
		mediaUploadBytes,
		mediaImageProcessingDuration,
		mediaImageProcessingErrorsTotal,
		mediaProcessingInFlight,
		mediaProcessingQueueWait,
		mediaCleanupRunsTotal,
		mediaCleanupDeletedTotal,
		mediaCleanupDuration,
	)
}

// IncMediaUpload counts a media upload attempt.
func IncMediaUpload(purpose, kind, result string) {
	mediaUploadsTotal.WithLabelValues(purpose, kind, result).Inc()
}

// ObserveMediaUploadBytes records the size of an uploaded file.
func ObserveMediaUploadBytes(purpose, kind string, size int64) {
	mediaUploadBytes.WithLabelValues(purpose, kind).Observe(float64(size))
}

// ObserveMediaImageProcessingDuration records image processing duration.
func ObserveMediaImageProcessingDuration(purpose string, duration time.Duration) {
	mediaImageProcessingDuration.WithLabelValues(purpose).Observe(duration.Seconds())
}

// IncMediaImageProcessingError counts an image processing failure.
func IncMediaImageProcessingError(purpose, reason string) {
	mediaImageProcessingErrorsTotal.WithLabelValues(purpose, reason).Inc()
}

// IncMediaProcessingInFlight increments the in-flight processing gauge.
func IncMediaProcessingInFlight() {
	mediaProcessingInFlight.Inc()
}

// DecMediaProcessingInFlight decrements the in-flight processing gauge.
func DecMediaProcessingInFlight() {
	mediaProcessingInFlight.Dec()
}

// ObserveMediaQueueWait records time spent waiting for a processing slot.
func ObserveMediaQueueWait(purpose string, duration time.Duration) {
	mediaProcessingQueueWait.WithLabelValues(purpose).Observe(duration.Seconds())
}

// ObserveMediaCleanup records one cleanup run outcome.
func ObserveMediaCleanup(duration time.Duration, result string, deleted int) {
	mediaCleanupRunsTotal.WithLabelValues(result).Inc()
	if deleted > 0 {
		mediaCleanupDeletedTotal.Add(float64(deleted))
	}
	mediaCleanupDuration.Observe(duration.Seconds())
}
