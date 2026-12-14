package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/redis/go-redis/v9"
)

// ErrInvalidWSTicket is returned when a WebSocket ticket is unknown, expired
// or already used.
var ErrInvalidWSTicket = errors.New("invalid websocket ticket")

// TicketStore issues one-time WebSocket tickets. The browser cannot attach
// an Authorization header to a WS handshake, so an authenticated client first
// asks for a short-lived ticket and then connects with it in the query
// string. A ticket dies the moment it is consumed.
type TicketStore struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewTicketStore(rdb *redis.Client, ttl time.Duration) *TicketStore {
	return &TicketStore{
		rdb: rdb,
		ttl: ttl,
	}
}

// Issue stores a new single-use ticket for the user and returns its raw
// value.
func (s *TicketStore) Issue(ctx context.Context, userID uuid.UUID) (string, error) {
	ticket, err := randomToken()
	if err != nil {
		return "", fmt.Errorf("generate ws ticket: %w", err)
	}

	if err := s.rdb.Set(ctx, ticketKey(ticket), userID.String(), s.ttl).Err(); err != nil {
		return "", fmt.Errorf("store ws ticket: %w", err)
	}

	return ticket, nil
}

// Consume validates the ticket and returns the user it was issued to. The
// ticket is deleted atomically, so a second connect attempt with it fails.
func (s *TicketStore) Consume(ctx context.Context, ticket string) (uuid.UUID, error) {
	if ticket == "" {
		return uuid.Nil(), ErrInvalidWSTicket
	}

	userID, err := s.rdb.GetDel(ctx, ticketKey(ticket)).Result()
	if errors.Is(err, redis.Nil) {
		return uuid.Nil(), ErrInvalidWSTicket
	}
	if err != nil {
		return uuid.Nil(), fmt.Errorf("consume ws ticket: %w", err)
	}

	id, err := uuid.Parse(userID)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("%w: parse user id %q: %w", ErrInvalidWSTicket, userID, err)
	}

	return id, nil
}

func randomToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func ticketKey(ticket string) string {
	return "ws_ticket:" + ticket
}
