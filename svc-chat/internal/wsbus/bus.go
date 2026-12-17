package wsbus

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/observability/metrics"
	"github.com/redis/go-redis/v9"
)

const (
	// DefaultChannel is the Redis Pub/Sub channel used to fan out WebSocket
	// events between svc-chat instances.
	DefaultChannel = "chat:ws:events"

	publishTimeout = 2 * time.Second
)

// LocalBroadcaster delivers an event to WebSocket connections registered on
// the current instance. *hub.Hub implements this interface.
type LocalBroadcaster interface {
	BroadcastToUsers(userIDs []uuid.UUID, e event.Event)
}

type envelope struct {
	Recipients []uuid.UUID     `json:"recipients"`
	Event      json.RawMessage `json:"event"`
}

type wireEvent struct {
	Type    event.EventType `json:"type"`
	ChatID  uuid.UUID       `json:"chat_id"`
	Payload json.RawMessage `json:"payload"`
}

// Bus publishes WebSocket events to Redis Pub/Sub and subscribes to the same
// channel. Every svc-chat instance receives events emitted by any instance
// and delivers them only to its local WebSocket connections.
type Bus struct {
	rdb     *redis.Client
	channel string
	local   LocalBroadcaster

	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
	started bool
}

func New(rdb *redis.Client, channel string, local LocalBroadcaster) *Bus {
	if channel == "" {
		channel = DefaultChannel
	}

	return &Bus{
		rdb:     rdb,
		channel: channel,
		local:   local,
		done:    make(chan struct{}),
	}
}

// Start subscribes to the Redis channel and blocks until Redis confirms the
// subscription, so events cannot be missed between startup and the first
// published message. The subscription lives until Close is called.
func (b *Bus) Start(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.started {
		return errors.New("ws event bus already started")
	}
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("ws event bus start: %w", err)
	}

	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	pubsub := b.rdb.Subscribe(runCtx, b.channel)
	if _, err := pubsub.Receive(runCtx); err != nil {
		cancel()
		_ = pubsub.Close()
		return fmt.Errorf("subscribe to redis channel %q: %w", b.channel, err)
	}

	b.cancel = cancel
	b.started = true

	go func() {
		defer close(b.done)
		defer func() {
			if err := pubsub.Close(); err != nil {
				slog.Error("ws_event_pubsub_close_failed", "error", err)
			}
		}()

		b.consume(runCtx, pubsub)
	}()

	slog.Info("ws_event_bus_started", "channel", b.channel)

	return nil
}

// Close stops the subscription and waits for the consumer goroutine to exit.
func (b *Bus) Close() {
	b.mu.Lock()
	started := b.started
	cancel := b.cancel
	b.mu.Unlock()

	if !started {
		return
	}
	if cancel != nil {
		cancel()
	}
	<-b.done
}

// BroadcastToUsers publishes the event for the given recipients to Redis.
// Every instance, including the publishing one, receives it via its own
// subscription and fans it out to local connections.
func (b *Bus) BroadcastToUsers(userIDs []uuid.UUID, e event.Event) {
	if len(userIDs) == 0 {
		return
	}

	start := time.Now()
	data, err := encodeEnvelope(userIDs, e)
	if err != nil {
		metrics.ObserveChatWSEventPublish(string(e.Type), err, time.Since(start))
		slog.Error(
			"ws_event_encode_failed",
			"channel", b.channel,
			"type", e.Type,
			"error", err,
		)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), publishTimeout)
	defer cancel()

	if err := b.rdb.Publish(ctx, b.channel, data).Err(); err != nil {
		metrics.ObserveChatWSEventPublish(string(e.Type), err, time.Since(start))
		slog.Error(
			"ws_event_publish_failed",
			"channel", b.channel,
			"type", e.Type,
			"chat_id", e.ChatID,
			"recipients_count", len(userIDs),
			"error", err,
		)
		return
	}

	metrics.ObserveChatWSEventPublish(string(e.Type), nil, time.Since(start))
}

func (b *Bus) consume(ctx context.Context, pubsub *redis.PubSub) {
	ch := pubsub.Channel()
	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-ch:
			if !ok {
				if ctx.Err() == nil {
					slog.Error("ws_event_subscription_closed", "channel", b.channel)
				}
				return
			}

			b.deliver(msg.Payload)
		}
	}
}

func (b *Bus) deliver(payload string) {
	recipients, e, err := decodeEnvelope([]byte(payload))
	if err != nil {
		metrics.IncChatWSEventReceived("error")
		slog.Warn(
			"ws_event_decode_failed",
			"channel", b.channel,
			"error", err,
		)
		return
	}

	metrics.IncChatWSEventReceived("ok")
	b.local.BroadcastToUsers(recipients, e)
}

func encodeEnvelope(userIDs []uuid.UUID, e event.Event) ([]byte, error) {
	eventJSON, err := json.Marshal(e)
	if err != nil {
		return nil, fmt.Errorf("marshal event: %w", err)
	}

	data, err := json.Marshal(envelope{
		Recipients: userIDs,
		Event:      eventJSON,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal envelope: %w", err)
	}

	return data, nil
}

func decodeEnvelope(data []byte) ([]uuid.UUID, event.Event, error) {
	var env envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, event.Event{}, fmt.Errorf("unmarshal envelope: %w", err)
	}

	if len(env.Recipients) == 0 {
		return nil, event.Event{}, errors.New("envelope has no recipients")
	}
	if len(env.Event) == 0 {
		return nil, event.Event{}, errors.New("envelope has no event")
	}

	var wire wireEvent
	if err := json.Unmarshal(env.Event, &wire); err != nil {
		return nil, event.Event{}, fmt.Errorf("unmarshal event: %w", err)
	}

	if wire.Type == "" {
		return nil, event.Event{}, errors.New("event type is empty")
	}
	if wire.ChatID == uuid.Nil() {
		return nil, event.Event{}, errors.New("event chat_id is empty")
	}

	recipients := make([]uuid.UUID, len(env.Recipients))
	copy(recipients, env.Recipients)

	return recipients, event.Event{
		Type:    wire.Type,
		ChatID:  wire.ChatID,
		Payload: wire.Payload,
	}, nil
}
