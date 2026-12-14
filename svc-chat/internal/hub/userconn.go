package hub

import (
	"log/slog"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/kkonst40/svc-chat/internal/domain/event"
)

const (
	pongWait           = 60 * time.Second
	pingPeriod         = 45 * time.Second
	writeWait          = 10 * time.Second
	sendChanBufferSize = 64
)

type UserConn struct {
	conn     *websocket.Conn
	send     chan event.Event
	done     chan struct{}
	doneOnce sync.Once
}

func NewUserConn(conn *websocket.Conn) *UserConn {
	return &UserConn{
		conn: conn,
		send: make(chan event.Event, sendChanBufferSize),
		done: make(chan struct{}),
	}
}

func (u *UserConn) closeDone() {
	u.doneOnce.Do(func() {
		close(u.done)
	})
}

func (u *UserConn) writeToConn() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		_ = u.conn.SetWriteDeadline(time.Now().Add(writeWait))
		_ = u.conn.WriteMessage(websocket.CloseMessage, []byte{})
		_ = u.conn.Close()
	}()

	for {
		select {
		case <-u.done:
			return

		case event, ok := <-u.send:
			if !ok {
				return
			}

			if err := u.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}

			if err := u.conn.WriteJSON(event); err != nil {
				slog.Debug(
					"websocket_write_failed",
					"error", err,
					"remote_addr", u.conn.RemoteAddr().String(),
				)
				return
			}

		case <-ticker.C:
			if err := u.conn.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return
			}
			if err := u.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (u *UserConn) readFromConn() {
	defer func() {
		_ = u.conn.Close()
	}()

	u.conn.SetReadLimit(512)
	if err := u.conn.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
		return
	}

	u.conn.SetPongHandler(func(string) error {
		return u.conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	for {
		_, _, err := u.conn.ReadMessage()
		if err != nil {
			return
		}
	}
}
