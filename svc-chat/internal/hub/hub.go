package hub

import (
	"context"
	"sync"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/observability/metrics"
)

type Hub struct {
	users        map[uuid.UUID]map[*UserConn]struct{}
	mu           sync.RWMutex
	conns        sync.WaitGroup
	shuttingDown bool
}

func NewHub() *Hub {
	return &Hub{
		users: make(map[uuid.UUID]map[*UserConn]struct{}),
	}
}

func (h *Hub) ServeConn(userID uuid.UUID, u *UserConn) {
	h.mu.Lock()
	if h.shuttingDown {
		h.mu.Unlock()
		_ = u.conn.Close()
		return
	}
	h.conns.Add(1)
	h.registerLocked(userID, u)
	h.mu.Unlock()

	metrics.IncChatWSConnectionsActive()
	metrics.IncChatWSConnection("opened")

	defer func() {
		h.Unregister(userID, u)
		close(u.send)
		_ = u.conn.Close()
		h.conns.Done()
		metrics.DecChatWSConnectionsActive()
		metrics.IncChatWSConnection("closed")
	}()

	go u.writeToConn()
	u.readFromConn()
}

func (h *Hub) Register(userID uuid.UUID, conn *UserConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.registerLocked(userID, conn)
}

func (h *Hub) registerLocked(userID uuid.UUID, conn *UserConn) {
	if _, ok := h.users[userID]; !ok {
		h.users[userID] = make(map[*UserConn]struct{})
	}
	h.users[userID][conn] = struct{}{}
}

func (h *Hub) Unregister(userID uuid.UUID, conn *UserConn) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if conns, ok := h.users[userID]; ok {
		delete(conns, conn)
		if len(conns) == 0 {
			delete(h.users, userID)
		}
	}
}

func (h *Hub) Shutdown(ctx context.Context) error {
	h.mu.Lock()
	h.shuttingDown = true
	conns := make([]*UserConn, 0)
	for _, userConns := range h.users {
		for conn := range userConns {
			conns = append(conns, conn)
		}
	}
	h.mu.Unlock()

	for _, conn := range conns {
		conn.closeDone()
	}

	done := make(chan struct{})
	go func() {
		h.conns.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *Hub) BroadcastToUsers(userIDs []uuid.UUID, e event.Event) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, id := range userIDs {
		for userConn := range h.users[id] {
			select {
			case userConn.send <- e:
			default:
				metrics.IncChatWSSlowClientDisconnected()
				userConn.closeDone()
			}
		}
	}
}
