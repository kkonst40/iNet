package hub

import (
	"context"
	"sync"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

func newTestUserConn(buffer int) *UserConn {
	return &UserConn{
		send: make(chan event.Event, buffer),
		done: make(chan struct{}),
	}
}

func TestRegisterUnregister(t *testing.T) {
	h := NewHub()
	conn := newTestUserConn(1)

	h.Register(testutil.UserID, conn)
	require.Len(t, h.users[testutil.UserID], 1)

	h.Register(testutil.UserID, conn)
	require.Len(t, h.users[testutil.UserID], 1)

	h.Unregister(testutil.UserID, conn)
	_, ok := h.users[testutil.UserID]
	require.False(t, ok)
}

func TestBroadcastToMultipleConnections(t *testing.T) {
	h := NewHub()
	first := newTestUserConn(1)
	second := newTestUserConn(1)
	h.Register(testutil.UserID, first)
	h.Register(testutil.UserID, second)

	want := testutil.NewEvent(event.CreateMsg, testutil.ChatID, event.CreateMsgEvent{MsgID: testutil.MessageID})
	h.BroadcastToUsers([]uuid.UUID{testutil.UserID}, want)

	for _, conn := range []*UserConn{first, second} {
		select {
		case got := <-conn.send:
			require.Equal(t, want.Type, got.Type)
			require.Equal(t, want.ChatID, got.ChatID)
		default:
			require.Fail(t, "connection did not receive the event")
		}
	}
}

func TestBroadcastSlowClientClosesDoneOnce(t *testing.T) {
	h := NewHub()
	conn := newTestUserConn(0)
	h.Register(testutil.UserID, conn)

	h.BroadcastToUsers([]uuid.UUID{testutil.UserID}, testutil.NewEvent(event.CreateMsg, testutil.ChatID, nil))

	select {
	case <-conn.done:
	default:
		require.Fail(t, "slow client done channel was not closed")
	}

	h.BroadcastToUsers([]uuid.UUID{testutil.UserID}, testutil.NewEvent(event.CreateMsg, testutil.ChatID, nil))
}

func TestBroadcastToUnknownUserIsNoop(t *testing.T) {
	h := NewHub()
	h.BroadcastToUsers([]uuid.UUID{testutil.OtherUserID}, testutil.NewEvent(event.CreateMsg, testutil.ChatID, nil))
}

func TestBroadcastConcurrentSlowClient(t *testing.T) {
	h := NewHub()
	conn := newTestUserConn(1)
	h.Register(testutil.UserID, conn)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.BroadcastToUsers([]uuid.UUID{testutil.UserID}, testutil.NewEvent(event.CreateMsg, testutil.ChatID, nil))
		}()
	}
	wg.Wait()

	select {
	case <-conn.done:
	default:
		require.Fail(t, "slow client done channel was not closed by concurrent broadcasts")
	}
}

func TestConcurrentRegisterUnregisterBroadcast(t *testing.T) {
	h := NewHub()
	conn := newTestUserConn(1)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.Register(testutil.UserID, conn)
			h.BroadcastToUsers([]uuid.UUID{testutil.UserID}, testutil.NewEvent(event.CreateMsg, testutil.ChatID, nil))
			h.Unregister(testutil.UserID, conn)
		}()
	}
	wg.Wait()
}

func TestShutdownClosesRegisteredConnections(t *testing.T) {
	h := NewHub()
	conn := newTestUserConn(1)
	h.Register(testutil.UserID, conn)

	require.NoError(t, h.Shutdown(context.Background()))

	select {
	case <-conn.done:
	default:
		require.Fail(t, "connection done channel was not closed")
	}

	require.NoError(t, h.Shutdown(context.Background()))
}
