package metrics

import "github.com/prometheus/client_golang/prometheus"

var (
	chatMessagesCreatedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "chat_messages_created_total",
		Help: "Total number of chat messages created.",
	}, []string{"kind"})

	chatMessagesForwardedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "chat_messages_forwarded_total",
		Help: "Total number of forwarded chat messages created.",
	})
)

func init() {
	registry.MustRegister(chatMessagesCreatedTotal, chatMessagesForwardedTotal)
}

// IncChatMessageCreated counts a created chat message by kind (text or media).
func IncChatMessageCreated(kind string) {
	chatMessagesCreatedTotal.WithLabelValues(kind).Inc()
}

// IncChatMessageForwarded counts a forwarded message creation.
func IncChatMessageForwarded() {
	chatMessagesForwardedTotal.Inc()
}
