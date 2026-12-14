package dispatcher

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

type fakeChatUserRepository struct {
	ids   map[uuid.UUID][]uuid.UUID
	err   error
	calls int
}

func (r *fakeChatUserRepository) GetChatUserIDs(_ context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	r.calls++
	if r.err != nil {
		return nil, r.err
	}

	return append([]uuid.UUID(nil), r.ids[chatID]...), nil
}

func TestPublish_ExplicitRecipients(t *testing.T) {
	repo := &fakeChatUserRepository{}
	broadcaster := &testutil.FakeBroadcaster{}
	dispatcher := New(broadcaster, repo)
	e := testutil.NewEvent(event.CreateMsg, testutil.ChatID, nil)

	dispatcher.Publish(e, testutil.UserID, testutil.OtherUserID)

	broadcasts := broadcaster.Broadcasts()
	require.Len(t, broadcasts, 1)
	require.Len(t, broadcasts[0].UserIDs, 2)
	require.Zero(t, repo.calls, "fallback lookup must not be called")
}

func TestPublish_FallbackLookup(t *testing.T) {
	repo := &fakeChatUserRepository{
		ids: map[uuid.UUID][]uuid.UUID{
			testutil.ChatID: {testutil.UserID, testutil.OtherUserID},
		},
	}
	broadcaster := &testutil.FakeBroadcaster{}
	dispatcher := New(broadcaster, repo)
	e := testutil.NewEvent(event.CreateMsg, testutil.ChatID, nil)

	dispatcher.Publish(e)

	require.Equal(t, 1, repo.calls)
	broadcasts := broadcaster.Broadcasts()
	require.Len(t, broadcasts, 1)
	require.Len(t, broadcasts[0].UserIDs, 2)
}

func TestPublish_FallbackLookupErrorIsSwallowed(t *testing.T) {
	repo := &fakeChatUserRepository{err: errors.New("db error")}
	broadcaster := &testutil.FakeBroadcaster{}
	dispatcher := New(broadcaster, repo)
	e := testutil.NewEvent(event.CreateMsg, testutil.ChatID, nil)

	dispatcher.Publish(e)

	broadcasts := broadcaster.Broadcasts()
	require.Len(t, broadcasts, 1)
	require.Empty(t, broadcasts[0].UserIDs, "recipients must be empty on lookup error")
}
