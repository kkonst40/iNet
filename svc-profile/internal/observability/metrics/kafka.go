package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var kafkaLatencyBuckets = []float64{
	0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10,
}

var (
	kafkaMessagesProducedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "kafka_messages_produced_total",
		Help: "Total number of Kafka messages produced.",
	}, []string{"topic", "result"})

	kafkaProduceDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "kafka_produce_duration_seconds",
		Help:    "Kafka message production duration in seconds.",
		Buckets: kafkaLatencyBuckets,
	}, []string{"topic"})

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
		kafkaMessagesProducedTotal,
		kafkaProduceDuration,
		kafkaMessagesConsumedTotal,
		kafkaConsumeDuration,
		kafkaFetchErrorsTotal,
		kafkaCommitErrorsTotal,
	)
}

// ObserveKafkaProduce records one Kafka produce attempt.
func ObserveKafkaProduce(topic string, err error, duration time.Duration) {
	result := "ok"
	if err != nil {
		result = "error"
	}

	kafkaMessagesProducedTotal.WithLabelValues(topic, result).Inc()
	kafkaProduceDuration.WithLabelValues(topic).Observe(duration.Seconds())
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
