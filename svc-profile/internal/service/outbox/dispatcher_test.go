package outbox

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/kkonst40/svc-profile/internal/domain/event"
	outboxrepo "github.com/kkonst40/svc-profile/internal/repo/outbox"
)

type fakeRepo struct {
	records  []outboxrepo.Record
	fetchErr error

	published []uuid.UUID
	failed    map[uuid.UUID]string
	retryAt   map[uuid.UUID]time.Time
	markErr   error
}

func (f *fakeRepo) FetchPending(context.Context, int) ([]outboxrepo.Record, error) {
	return f.records, f.fetchErr
}

func (f *fakeRepo) MarkPublished(_ context.Context, id uuid.UUID) error {
	f.published = append(f.published, id)
	return f.markErr
}

func (f *fakeRepo) MarkFailed(_ context.Context, id uuid.UUID, reason string, retryAt time.Time) error {
	if f.failed == nil {
		f.failed = make(map[uuid.UUID]string)
		f.retryAt = make(map[uuid.UUID]time.Time)
	}
	f.failed[id] = reason
	f.retryAt[id] = retryAt
	return nil
}

type fakePublisher struct {
	err    error
	keys   []string
	values [][]byte
}

func (f *fakePublisher) Publish(_ context.Context, key string, value []byte) error {
	if f.err != nil {
		return f.err
	}
	f.keys = append(f.keys, key)
	f.values = append(f.values, value)
	return nil
}

func TestDispatcherPublishesAndMarksEvent(t *testing.T) {
	t.Parallel()

	userID := uuid.MustParse("0197c1a2-7d3f-7c4b-9a11-3f4f6c8a2b10")
	evt, err := event.NewProfileUpdated(userID, "alice", "Alice", "/media/users/alice_avatar.png", 1)
	if err != nil {
		t.Fatalf("NewProfileUpdated() error = %v", err)
	}

	repo := &fakeRepo{records: []outboxrepo.Record{{Event: evt, Attempts: 1}}}
	publisher := &fakePublisher{}
	dispatcher := New(repo, publisher, Config{})

	dispatcher.process(context.Background())

	if len(publisher.values) != 1 {
		t.Fatalf("published values = %d, want 1", len(publisher.values))
	}
	if publisher.keys[0] != event.ProfileUpdatedMessageKey(userID) {
		t.Fatalf("key = %q, want %q", publisher.keys[0], event.ProfileUpdatedMessageKey(userID))
	}
	if len(repo.published) != 1 || repo.published[0] != evt.ID {
		t.Fatalf("published IDs = %v, want %v", repo.published, evt.ID)
	}
}

func TestDispatcherMarksFailedWhenPublishFails(t *testing.T) {
	t.Parallel()

	evt, err := event.NewProfileUpdated(uuid.New(), "alice", "Alice", "", 1)
	if err != nil {
		t.Fatalf("NewProfileUpdated() error = %v", err)
	}

	repo := &fakeRepo{records: []outboxrepo.Record{{Event: evt, Attempts: 2}}}
	publisher := &fakePublisher{err: errors.New("broker unavailable")}
	dispatcher := New(repo, publisher, Config{})

	dispatcher.process(context.Background())

	if len(repo.published) != 0 {
		t.Fatalf("published IDs = %v, want none", repo.published)
	}
	if _, ok := repo.failed[evt.ID]; !ok {
		t.Fatalf("event %v was not marked failed", evt.ID)
	}
	if !repo.retryAt[evt.ID].After(time.Now()) {
		t.Fatal("retry time must be in the future")
	}
}

func TestDispatcherMarksInvalidEventFailedWithoutPublishing(t *testing.T) {
	t.Parallel()

	evt := event.Envelope{
		ID:            uuid.New(),
		Type:          event.TypeProfileUpdated,
		SchemaVersion: event.CurrentSchemaVersion,
		OccurredAt:    time.Now().UTC(),
		Payload:       []byte(`{"user_id":`),
		Key:           event.ProfileUpdatedMessageKey(uuid.New()),
	}

	repo := &fakeRepo{records: []outboxrepo.Record{{Event: evt, Attempts: 1}}}
	publisher := &fakePublisher{}
	dispatcher := New(repo, publisher, Config{})

	dispatcher.process(context.Background())

	if len(publisher.values) != 0 {
		t.Fatalf("published values = %d, want 0", len(publisher.values))
	}
	if _, ok := repo.failed[evt.ID]; !ok {
		t.Fatalf("event %v was not marked failed", evt.ID)
	}
}

func TestRetryDelay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		attempts int
		want     time.Duration
	}{
		{attempts: 0, want: time.Second},
		{attempts: 1, want: time.Second},
		{attempts: 2, want: 2 * time.Second},
		{attempts: 3, want: 4 * time.Second},
		{attempts: 10, want: time.Minute},
	}

	for _, tt := range tests {
		if got := retryDelay(tt.attempts); got != tt.want {
			t.Fatalf("retryDelay(%d) = %s, want %s", tt.attempts, got, tt.want)
		}
	}
}
