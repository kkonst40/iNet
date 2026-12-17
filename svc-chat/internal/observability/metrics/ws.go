package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	chatWSConnectionsActive = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "chat_ws_connections_active",
		Help: "Number of active WebSocket connections on this instance.",
	})

	chatWSConnectionsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "chat_ws_connections_total",
		Help: "Total number of WebSocket connection events.",
	}, []string{"result"})

	chatWSSlowClientsDisconnected = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "chat_ws_slow_clients_disconnected_total",
		Help: "Total number of WebSocket clients disconnected because their send buffer was full.",
	})

	chatWSEventsPublished = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "chat_ws_events_published_total",
		Help: "Total number of WebSocket events published to Redis Pub/Sub.",
	}, []string{"type", "result"})

	chatWSPublishDuration = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "chat_ws_publish_duration_seconds",
		Help:    "WebSocket event publication duration in seconds.",
		Buckets: fastLatencyBuckets,
	})

	chatWSEventsReceived = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "chat_ws_events_received_total",
		Help: "Total number of WebSocket events received from Redis Pub/Sub.",
	}, []string{"result"})
)

func init() {
	registry.MustRegister(
		chatWSConnectionsActive,
		chatWSConnectionsTotal,
		chatWSSlowClientsDisconnected,
		chatWSEventsPublished,
		chatWSPublishDuration,
		chatWSEventsReceived,
	)
}

// IncChatWSConnectionsActive increments the active WebSocket connection gauge.
func IncChatWSConnectionsActive() {
	chatWSConnectionsActive.Inc()
}

// DecChatWSConnectionsActive decrements the active WebSocket connection gauge.
func DecChatWSConnectionsActive() {
	chatWSConnectionsActive.Dec()
}

// IncChatWSConnection counts a WebSocket connection event.
func IncChatWSConnection(result string) {
	chatWSConnectionsTotal.WithLabelValues(result).Inc()
}

// IncChatWSSlowClientDisconnected counts a slow client disconnect.
func IncChatWSSlowClientDisconnected() {
	chatWSSlowClientsDisconnected.Inc()
}

// ObserveChatWSEventPublish records a WebSocket event publication attempt.
func ObserveChatWSEventPublish(eventType string, err error, duration time.Duration) {
	result := "ok"
	if err != nil {
		result = "error"
	}

	chatWSEventsPublished.WithLabelValues(eventType, result).Inc()
	chatWSPublishDuration.Observe(duration.Seconds())
}

// IncChatWSEventReceived counts a WebSocket event received from Redis Pub/Sub.
func IncChatWSEventReceived(result string) {
	chatWSEventsReceived.WithLabelValues(result).Inc()
}
