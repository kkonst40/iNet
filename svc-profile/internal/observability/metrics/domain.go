package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	profileUpdatesTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "profile_updates_total",
		Help: "Total number of successful profile updates.",
	})

	profilePhotoUploadsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "profile_photo_uploads_total",
		Help: "Total number of profile photo upload attempts.",
	}, []string{"result"})

	profileAvatarGenerationDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "profile_avatar_generation_duration_seconds",
		Help:    "Duration of avatar generation in seconds.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	})

	profileAvatarGenerationErrors = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "profile_avatar_generation_errors_total",
		Help: "Total number of avatar generation failures.",
	})
)

func init() {
	registry.MustRegister(
		profileUpdatesTotal,
		profilePhotoUploadsTotal,
		profileAvatarGenerationDuration,
		profileAvatarGenerationErrors,
	)
}

// IncProfileUpdated counts a successful profile update.
func IncProfileUpdated() {
	profileUpdatesTotal.Inc()
}

// IncProfilePhotoUpload counts a profile photo upload attempt.
func IncProfilePhotoUpload(result string) {
	profilePhotoUploadsTotal.WithLabelValues(result).Inc()
}

// ObserveProfileAvatarGeneration records avatar generation duration and error.
func ObserveProfileAvatarGeneration(duration time.Duration, err error) {
	profileAvatarGenerationDuration.Observe(duration.Seconds())
	if err != nil {
		profileAvatarGenerationErrors.Inc()
	}
}
