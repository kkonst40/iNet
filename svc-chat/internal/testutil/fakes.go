package testutil

import (
	"context"
	"sync"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/domain/event"
)

type PublishedEvent struct {
	Event   event.Event
	UserIDs []uuid.UUID
}

type FakeDispatcher struct {
	mu             sync.Mutex
	published      []PublishedEvent
	panicOnPublish bool
}

func (d *FakeDispatcher) Publish(e event.Event, userIDs ...uuid.UUID) {
	d.mu.Lock()
	panicOnPublish := d.panicOnPublish
	d.mu.Unlock()

	if panicOnPublish {
		panic("dispatcher publish panic")
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	d.published = append(d.published, PublishedEvent{
		Event:   e,
		UserIDs: append([]uuid.UUID(nil), userIDs...),
	})
}

func (d *FakeDispatcher) Published() []PublishedEvent {
	d.mu.Lock()
	defer d.mu.Unlock()

	result := make([]PublishedEvent, len(d.published))
	copy(result, d.published)

	return result
}

func (d *FakeDispatcher) SetPanicOnPublish(panicOnPublish bool) {
	d.mu.Lock()
	defer d.mu.Unlock()

	d.panicOnPublish = panicOnPublish
}

type Broadcast struct {
	UserIDs []uuid.UUID
	Event   event.Event
}

type FakeBroadcaster struct {
	mu         sync.Mutex
	broadcasts []Broadcast
}

func (b *FakeBroadcaster) BroadcastToUsers(userIDs []uuid.UUID, e event.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.broadcasts = append(b.broadcasts, Broadcast{
		UserIDs: append([]uuid.UUID(nil), userIDs...),
		Event:   e,
	})
}

func (b *FakeBroadcaster) Broadcasts() []Broadcast {
	b.mu.Lock()
	defer b.mu.Unlock()

	result := make([]Broadcast, len(b.broadcasts))
	copy(result, b.broadcasts)

	return result
}

type FakeChatUserIDs struct {
	IDs map[uuid.UUID][]uuid.UUID
	Err error
}

func (f *FakeChatUserIDs) GetChatUserIDs(_ context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	if f.Err != nil {
		return nil, f.Err
	}

	return append([]uuid.UUID(nil), f.IDs[chatID]...), nil
}
