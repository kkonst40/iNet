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
)

func init() {
	registry.MustRegister(kafkaMessagesProducedTotal, kafkaProduceDuration)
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
