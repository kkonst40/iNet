package metrics

import (
	"context"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// OutboxStatsProvider returns the number of pending outbox events and the age
// in seconds of the oldest pending event.
type OutboxStatsProvider func(ctx context.Context) (pending int64, oldestAgeSeconds float64, err error)

var (
	outboxFetchErrorsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "outbox_fetch_errors_total",
		Help: "Total number of failed outbox fetch attempts.",
	})

	outboxPublishedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "outbox_published_total",
		Help: "Total number of outbox events successfully published and marked as published.",
	})

	outboxPublishFailedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "outbox_publish_failed_total",
		Help: "Total number of outbox event publish attempts that failed.",
	})

	outboxBatchSize = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "outbox_batch_size",
		Help:    "Number of outbox events fetched per poll.",
		Buckets: []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000},
	})

	outboxPendingDesc = prometheus.NewDesc(
		"outbox_pending_events",
		"Number of unpublished outbox events.",
		nil, nil,
	)
	outboxOldestPendingAgeDesc = prometheus.NewDesc(
		"outbox_oldest_pending_age_seconds",
		"Age in seconds of the oldest unpublished outbox event.",
		nil, nil,
	)

	outboxStatsMu       sync.RWMutex
	outboxStatsProvider OutboxStatsProvider
)

func init() {
	registry.MustRegister(
		outboxFetchErrorsTotal,
		outboxPublishedTotal,
		outboxPublishFailedTotal,
		outboxBatchSize,
		outboxCollector{},
	)
}

// RegisterOutboxStats registers the source of the outbox pending gauges.
func RegisterOutboxStats(provider OutboxStatsProvider) {
	outboxStatsMu.Lock()
	outboxStatsProvider = provider
	outboxStatsMu.Unlock()
}

// IncOutboxFetchError counts a failed outbox poll.
func IncOutboxFetchError() {
	outboxFetchErrorsTotal.Inc()
}

// IncOutboxPublished counts an outbox event marked as published.
func IncOutboxPublished() {
	outboxPublishedTotal.Inc()
}

// IncOutboxPublishFailed counts a failed outbox publish attempt.
func IncOutboxPublishFailed() {
	outboxPublishFailedTotal.Inc()
}

// ObserveOutboxBatch records the number of events returned by one poll.
func ObserveOutboxBatch(size int) {
	outboxBatchSize.Observe(float64(size))
}

type outboxCollector struct{}

func (outboxCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- outboxPendingDesc
	ch <- outboxOldestPendingAgeDesc
}

func (outboxCollector) Collect(ch chan<- prometheus.Metric) {
	outboxStatsMu.RLock()
	provider := outboxStatsProvider
	outboxStatsMu.RUnlock()

	if provider == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	pending, oldestAgeSeconds, err := provider(ctx)
	if err != nil {
		return
	}

	ch <- prometheus.MustNewConstMetric(outboxPendingDesc, prometheus.GaugeValue, float64(pending))
	ch <- prometheus.MustNewConstMetric(outboxOldestPendingAgeDesc, prometheus.GaugeValue, oldestAgeSeconds)
}
