package ws

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/api/limit/conntracker"
	"github.com/kkonst40/svc-chat/internal/hub"
	"github.com/kkonst40/svc-chat/internal/service/auth"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

func TestHandleConnection_RejectsConnectionAboveLimit(t *testing.T) {
	handler := New(hub.NewHub(), conntracker.New(0))
	request := httptest.NewRequest(http.MethodGet, "/connect", nil)
	request = request.WithContext(auth.ContextWithUserID(request.Context(), testutil.UserID))
	recorder := httptest.NewRecorder()

	handler.HandleConnection(recorder, request)

	require.Equal(t, http.StatusTooManyRequests, recorder.Code)
}

func TestHandleConnection_RejectsForeignOrigin(t *testing.T) {
	handler := New(hub.NewHub(), conntracker.New(10))
	request := httptest.NewRequest(http.MethodGet, "/connect", nil)
	request = request.WithContext(auth.ContextWithUserID(request.Context(), testutil.UserID))
	request.Header.Set("Origin", "https://evil.example")
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", "websocket")
	request.Header.Set("Sec-WebSocket-Version", "13")
	request.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	recorder := httptest.NewRecorder()

	handler.HandleConnection(recorder, request)

	require.Equal(t, http.StatusForbidden, recorder.Code)
}
