package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var kafkaLatencyBuckets = []float64{
	0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10,
}

var (
	kafkaMessagesConsumedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "kafka_messages_consumed_total",
		Help: "Total number of Kafka messages consumed.",
	}, []string{"topic", "result"})

	kafkaConsumeDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "kafka_consume_duration_seconds",
		Help:    "Kafka message handling duration in seconds.",
		Buckets: kafkaLatencyBuckets,
	}, []string{"topic"})

	kafkaFetchErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "kafka_fetch_errors_total",
		Help: "Total number of Kafka fetch errors.",
	}, []string{"topic"})

	kafkaCommitErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "kafka_commit_errors_total",
		Help: "Total number of Kafka offset commit errors.",
	}, []string{"topic"})
)

func init() {
	registry.MustRegister(
		kafkaMessagesConsumedTotal,
		kafkaConsumeDuration,
		kafkaFetchErrorsTotal,
		kafkaCommitErrorsTotal,
	)
}

// ObserveKafkaConsume records one consumed Kafka message handling outcome.
func ObserveKafkaConsume(topic, result string, duration time.Duration) {
	kafkaMessagesConsumedTotal.WithLabelValues(topic, result).Inc()
	kafkaConsumeDuration.WithLabelValues(topic).Observe(duration.Seconds())
}

// IncKafkaFetchError counts a Kafka fetch error.
func IncKafkaFetchError(topic string) {
	kafkaFetchErrorsTotal.WithLabelValues(topic).Inc()
}

// IncKafkaCommitError counts a Kafka offset commit error.
func IncKafkaCommitError(topic string) {
	kafkaCommitErrorsTotal.WithLabelValues(topic).Inc()
}
