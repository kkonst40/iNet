package eventbus

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/kkonst40/svc-profile/internal/config"
	"github.com/kkonst40/svc-profile/internal/observability/metrics"
	"github.com/segmentio/kafka-go"
)

// errPoisonMessage marks a message that can never be processed (malformed
// JSON, unsupported schema version/type, invalid payload). Such messages are
// logged and committed so they do not block the partition forever.
var errPoisonMessage = errors.New("poison message")

type LoginUpdater interface {
	UpdateLogin(ctx context.Context, userID uuid.UUID, login string, loginVersion int64) error
}

type Consumer struct {
	reader       *kafka.Reader
	loginUpdater LoginUpdater
}

const (
	// Every service needs its own consumer group: sharing a group would split
	// the user-events stream between services instead of broadcasting it.
	topicConsumerGroup = "profile-consumer-group"

	fetchRetryMin = time.Second
	fetchRetryMax = 30 * time.Second
)

func NewConsumer(cfg *config.Config, loginUpdater LoginUpdater) *Consumer {
	return &Consumer{
		reader: kafka.NewReader(kafka.ReaderConfig{
			Brokers:        []string{fmt.Sprintf("%s:%s", cfg.Kafka.Host, cfg.Kafka.Port)},
			GroupID:        topicConsumerGroup,
			Topic:          topicUserEvents,
			CommitInterval: 0,
			StartOffset:    kafka.FirstOffset,
			MaxWait:        time.Second,
		}),
		loginUpdater: loginUpdater,
	}
}

func (c *Consumer) Run(ctx context.Context) {
	defer func() {
		if err := c.reader.Close(); err != nil {
			slog.Error("kafka_reader_close_failed", "error", err)
		}
	}()

	retryDelay := fetchRetryMin

	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}

			metrics.IncKafkaFetchError(topicUserEvents)
			slog.Error("kafka_fetch_failed", "error", err, "retry_in", retryDelay)

			timer := time.NewTimer(retryDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}

			retryDelay = min(retryDelay*2, fetchRetryMax)
			continue
		}
		retryDelay = fetchRetryMin

		slog.Debug(
			"kafka_record",
			"topic", msg.Topic,
			"partition", msg.Partition,
			"offset", msg.Offset,
			"key_len", len(msg.Key),
			"value_bytes", len(msg.Value),
		)

		handleStart := time.Now()
		if err := c.handleMessage(ctx, msg.Value); err != nil {
			result := "error"
			if errors.Is(err, errPoisonMessage) {
				result = "poison"
			}
			metrics.ObserveKafkaConsume(msg.Topic, result, time.Since(handleStart))

			slog.Error(
				"kafka_message_failed",
				"topic", msg.Topic,
				"partition", msg.Partition,
				"offset", msg.Offset,
				"key_len", len(msg.Key),
				"error", err,
			)

			// Transient failures (for example PostgreSQL is down) are not
			// committed, so they can be replayed after a restart. Poison
			// messages are committed below and therefore skipped.
			if !errors.Is(err, errPoisonMessage) {
				continue
			}
		} else {
			metrics.ObserveKafkaConsume(msg.Topic, "ok", time.Since(handleStart))
		}

		commitCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := c.reader.CommitMessages(commitCtx, msg); err != nil {
			metrics.IncKafkaCommitError(msg.Topic)
			slog.Error(
				"kafka_commit_failed",
				"topic", msg.Topic,
				"partition", msg.Partition,
				"offset", msg.Offset,
				"error", err,
			)
		}
		cancel()
	}
}

func (c *Consumer) handleMessage(ctx context.Context, data []byte) error {
	envelope, err := decodeEvent(data)
	if err != nil {
		return fmt.Errorf("%w: %w", errPoisonMessage, err)
	}

	switch envelope.Type {
	case eventTypeLoginUpdate:
		var payload loginUpdatePayload
		if err := envelope.payloadAs(&payload); err != nil {
			return fmt.Errorf("%w: %w", errPoisonMessage, err)
		}

		if err := c.loginUpdater.UpdateLogin(
			ctx,
			payload.UserID,
			payload.Login,
			payload.LoginVersion,
		); err != nil {
			return fmt.Errorf("update login: %w", err)
		}

		slog.DebugContext(
			ctx,
			"user_login_updated",
			"event_id", envelope.ID,
			"user_id", payload.UserID,
		)

	default:
		return fmt.Errorf("%w: unexpected event type %q", errPoisonMessage, envelope.Type)
	}

	return nil
}
