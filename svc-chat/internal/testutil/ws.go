package testutil

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kkonst40/svc-chat/internal/domain/event"
)

const wsTimeout = 2 * time.Second

func DialWebSocket(t *testing.T, serverURL string, header http.Header) *websocket.Conn {
	t.Helper()

	wsURL := "ws" + strings.TrimPrefix(serverURL, "http")
	conn, response, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		if response != nil {
			t.Fatalf("dial websocket: %v (status %d)", err, response.StatusCode)
		}
		t.Fatalf("dial websocket: %v", err)
	}

	t.Cleanup(func() {
		_ = conn.Close()
	})

	return conn
}

func ReadWebSocketEvent(t *testing.T, conn *websocket.Conn) event.Event {
	t.Helper()

	if err := conn.SetReadDeadline(time.Now().Add(wsTimeout)); err != nil {
		t.Fatalf("set websocket read deadline: %v", err)
	}

	_, payload, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read websocket message: %v", err)
	}

	var result event.Event
	if err := json.Unmarshal(payload, &result); err != nil {
		t.Fatalf("decode websocket event: %v", err)
	}

	return result
}
