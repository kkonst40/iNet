package ws

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kkonst40/svc-chat/internal/api/handler"
	"github.com/kkonst40/svc-chat/internal/api/limit/conntracker"
	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/hub"
	"github.com/kkonst40/svc-chat/internal/observability/metrics"
	"github.com/kkonst40/svc-chat/internal/service/auth"
)

type Handler struct {
	hub         *hub.Hub
	connTracker *conntracker.ConnTracker
}

func New(hub *hub.Hub, connTracker *conntracker.ConnTracker) *Handler {
	return &Handler{
		hub:         hub,
		connTracker: connTracker,
	}
}

var upgrader = websocket.Upgrader{
	ReadBufferSize:   4096,
	WriteBufferSize:  4096,
	HandshakeTimeout: 10 * time.Second,
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		if origin == "" {
			return true
		}

		u, err := url.Parse(origin)
		if err != nil {
			return false
		}

		if u.Hostname() == "localhost" {
			return true
		}
		return false
	},
}

func (h *Handler) HandleConnection(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requesterID := auth.GetUserID(ctx)

	clientIP := handler.GetRealIP(r)

	if !h.connTracker.Acquire(clientIP) {
		metrics.IncChatWSConnection("limit_rejected")
		handler.WriteError(ctx, w, fmt.Errorf("%w: from IP %s", errs.ErrTooManyOpenConnections, clientIP))
		return
	}
	defer h.connTracker.Release(clientIP)

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		metrics.IncChatWSConnection("upgrade_failed")
		slog.WarnContext(
			ctx,
			"websocket_upgrade_failed",
			"error", err,
			"user_id", requesterID,
			"client_ip", clientIP,
		)
		return
	}

	userConn := hub.NewUserConn(conn)

	h.hub.ServeConn(requesterID, userConn)
}
