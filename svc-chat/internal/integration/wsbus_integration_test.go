//go:build integration

package integration_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/gorilla/websocket"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/hub"
	"github.com/kkonst40/svc-chat/internal/testutil"
	"github.com/kkonst40/svc-chat/internal/wsbus"
)

// newWSBusInstance emulates one svc-chat pod with its own local hub and event
// bus, and connects a WebSocket client for userID to it.
func newWSBusInstance(
	t *testing.T,
	rdb *goredis.Client,
	channel string,
	userID uuid.UUID,
) (*hub.Hub, *wsbus.Bus, *websocket.Conn) {
	t.Helper()

	localHub := hub.NewHub()
	ready := make(chan struct{})
	upgrader := websocket.Upgrader{
		CheckOrigin: func(*http.Request) bool { return true },
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}

		userConn := hub.NewUserConn(conn)
		localHub.Register(userID, userConn)
		close(ready)
		localHub.ServeConn(userID, userConn)
	}))
	t.Cleanup(server.Close)

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = localHub.Shutdown(ctx)
	})

	bus := wsbus.New(rdb, channel, localHub)
	require.NoError(t, bus.Start(context.Background()))
	t.Cleanup(bus.Close)

	conn := testutil.DialWebSocket(t, server.URL, nil)
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		t.Fatal("websocket connection was not registered in time")
	}

	return localHub, bus, conn
}

func TestWSEventBusDeliversEventsBetweenInstances(t *testing.T) {
	rdb := goredis.NewClient(&goredis.Options{Addr: testRedisAddr})
	t.Cleanup(func() {
		if err := rdb.Close(); err != nil {
			t.Logf("close redis client: %v", err)
		}
	})

	channel := "chat:ws:events:test:" + uuid.New().String()
	aliceID := uuid.New()
	bobID := uuid.New()
	carolID := uuid.New()

	_, _, alicePodAConn := newWSBusInstance(t, rdb, channel, aliceID)
	_, _, alicePodBConn := newWSBusInstance(t, rdb, channel, aliceID)
	_, busB, bobConn := newWSBusInstance(t, rdb, channel, bobID)
	_, _, carolConn := newWSBusInstance(t, rdb, channel, carolID)

	wantPayload := event.CreateMsgEvent{
		MsgID:    uuid.New(),
		UserID:   bobID,
		UserName: "bob",
		Text:     "hello across pods",
	}
	wantEvent := event.Event{
		Type:    event.CreateMsg,
		ChatID:  uuid.New(),
		Payload: wantPayload,
	}

	// Simulate an HTTP request handled by pod B while Alice is connected to
	// pod A (and another tab to pod B).
	busB.BroadcastToUsers([]uuid.UUID{aliceID, bobID}, wantEvent)

	for name, conn := range map[string]*websocket.Conn{
		"alice on pod A": alicePodAConn,
		"alice on pod B": alicePodBConn,
		"bob on pod B":   bobConn,
	} {
		t.Run(name, func(t *testing.T) {
			got := testutil.ReadWebSocketEvent(t, conn)
			require.Equal(t, wantEvent.Type, got.Type)
			require.Equal(t, wantEvent.ChatID, got.ChatID)

			payload, ok := got.Payload.(map[string]any)
			require.True(t, ok, "payload must be a JSON object")
			require.Equal(t, wantPayload.MsgID.String(), payload["msg_id"])
			require.Equal(t, bobID.String(), payload["user_id"])
			require.Equal(t, wantPayload.UserName, payload["user_name"])
			require.Equal(t, wantPayload.Text, payload["text"])
		})
	}

	t.Run("carol is not a recipient", func(t *testing.T) {
		require.NoError(t, carolConn.SetReadDeadline(time.Now().Add(300*time.Millisecond)))
		_, _, err := carolConn.ReadMessage()
		require.Error(t, err)

		var netErr net.Error
		require.ErrorAs(t, err, &netErr)
		require.True(t, netErr.Timeout())
	})
}
