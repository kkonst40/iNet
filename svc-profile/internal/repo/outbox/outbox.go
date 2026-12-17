package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
	"github.com/kkonst40/svc-profile/internal/domain/event"
)

// DBTX is the subset of pgx used by Enqueue. It is implemented by both
// *pgxpool.Pool and pgx.Tx.
type DBTX interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// Record is a pending outbox row claimed by the dispatcher.
type Record struct {
	Event    event.Envelope
	Attempts int
}

type Repo struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repo {
	return &Repo{db: db}
}

// Enqueue inserts an event into the outbox. It must be called with the same
// pgx.Tx that performs the business data change, otherwise the outbox pattern
// loses its atomicity guarantee.
func Enqueue(ctx context.Context, db DBTX, evt event.Envelope) error {
	if evt.Key == "" {
		return errors.New("outbox: event key is empty")
	}
	if err := evt.Validate(); err != nil {
		return fmt.Errorf("outbox: %w", err)
	}

	const query = `
		INSERT INTO profile_outbox (
			id,
			event_type,
			schema_version,
			message_key,
			payload,
			occurred_at
		)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6)
	`

	_, err := db.Exec(
		ctx,
		query,
		evt.ID,
		string(evt.Type),
		evt.SchemaVersion,
		evt.Key,
		string(evt.Payload),
		evt.OccurredAt,
	)
	if err != nil {
		return fmt.Errorf("%w: enqueue event: %w", errs.ErrDatabase, err)
	}

	return nil
}

// FetchPending claims up to limit unpublished rows. Rows are locked with
// SKIP LOCKED, which makes it safe to run several dispatchers concurrently.
// The claim increments attempts, but leaves the row due so a crashed
// dispatcher retries it on the next poll.
func (r *Repo) FetchPending(ctx context.Context, limit int) ([]Record, error) {
	if limit <= 0 {
		return nil, nil
	}

	const query = `
		WITH pending AS (
			SELECT id
			FROM profile_outbox
			WHERE published_at IS NULL
			  AND next_attempt_at <= now()
			ORDER BY created_at, id
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE profile_outbox AS o
		SET attempts = o.attempts + 1
		FROM pending
		WHERE o.id = pending.id
		RETURNING
			o.id,
			o.event_type,
			o.schema_version,
			o.message_key,
			o.payload,
			o.occurred_at,
			o.attempts
	`

	rows, err := r.db.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("%w: fetch pending outbox events: %w", errs.ErrDatabase, err)
	}
	defer rows.Close()

	records := make([]Record, 0, limit)
	for rows.Next() {
		var (
			id         uuid.UUID
			eventType  string
			version    int
			key        string
			payload    []byte
			occurredAt time.Time
			attempts   int
		)

		if err := rows.Scan(
			&id,
			&eventType,
			&version,
			&key,
			&payload,
			&occurredAt,
			&attempts,
		); err != nil {
			return nil, fmt.Errorf("%w: scan outbox event: %w", errs.ErrDatabase, err)
		}

		records = append(records, Record{
			Event: event.Envelope{
				ID:            id,
				Type:          event.Type(eventType),
				SchemaVersion: version,
				OccurredAt:    occurredAt,
				Payload:       json.RawMessage(payload),
				Key:           key,
			},
			Attempts: attempts,
		})
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: read outbox events: %w", errs.ErrDatabase, err)
	}

	return records, nil
}

// MarkPublished marks an event as successfully delivered to Kafka.
func (r *Repo) MarkPublished(ctx context.Context, id uuid.UUID) error {
	const query = `
		UPDATE profile_outbox
		SET published_at = now(),
		    last_error = NULL
		WHERE id = $1
		  AND published_at IS NULL
	`

	if _, err := r.db.Exec(ctx, query, id); err != nil {
		return fmt.Errorf("%w: mark outbox event published: %w", errs.ErrDatabase, err)
	}

	return nil
}

// PendingStats returns the number of unpublished outbox events and the age in
// seconds of the oldest unpublished event.
func (r *Repo) PendingStats(ctx context.Context) (int64, float64, error) {
	const query = `
		SELECT count(*),
		       COALESCE(EXTRACT(EPOCH FROM now() - min(created_at)), 0)::float8
		FROM profile_outbox
		WHERE published_at IS NULL
	`

	var (
		pending   int64
		oldestAge float64
	)
	if err := r.db.QueryRow(ctx, query).Scan(&pending, &oldestAge); err != nil {
		return 0, 0, fmt.Errorf("%w: outbox stats: %w", errs.ErrDatabase, err)
	}

	return pending, oldestAge, nil
}

// MarkFailed records a delivery error and schedules the next attempt.
func (r *Repo) MarkFailed(ctx context.Context, id uuid.UUID, reason string, retryAt time.Time) error {
	const query = `
		UPDATE profile_outbox
		SET last_error = $2,
		    next_attempt_at = $3
		WHERE id = $1
		  AND published_at IS NULL
	`

	if _, err := r.db.Exec(ctx, query, id, reason, retryAt); err != nil {
		return fmt.Errorf("%w: mark outbox event failed: %w", errs.ErrDatabase, err)
	}

	return nil
}
