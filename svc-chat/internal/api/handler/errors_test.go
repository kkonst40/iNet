package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
)

func TestMapErrorStatusCode(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
	}{
		{name: "chat not found", err: fmt.Errorf("wrapped: %w", errs.ErrChatNotFound), wantStatus: http.StatusNotFound},
		{name: "user not found", err: fmt.Errorf("wrapped: %w", errs.ErrUserNotFound), wantStatus: http.StatusNotFound},
		{name: "message not found", err: fmt.Errorf("wrapped: %w", errs.ErrMsgNotFound), wantStatus: http.StatusNotFound},
		{name: "invalid request", err: fmt.Errorf("wrapped: %w", errs.ErrInvalidRequest), wantStatus: http.StatusBadRequest},
		{name: "invalid action", err: fmt.Errorf("wrapped: %w", errs.ErrInvalidAction), wantStatus: http.StatusBadRequest},
		{name: "forbidden", err: fmt.Errorf("wrapped: %w", errs.ErrForbidden), wantStatus: http.StatusForbidden},
		{name: "conflict", err: fmt.Errorf("wrapped: %w", errs.ErrConflict), wantStatus: http.StatusConflict},
		{name: "owner must transfer", err: fmt.Errorf("wrapped: %w", errs.ErrOwnerMustTransfer), wantStatus: http.StatusConflict},
		{name: "chat user limit", err: fmt.Errorf("wrapped: %w", errs.ErrChatUserLimit), wantStatus: http.StatusConflict},
		{name: "personal chat leave", err: fmt.Errorf("wrapped: %w", errs.ErrPersonalChatLeave), wantStatus: http.StatusConflict},
		{name: "unauthorized", err: fmt.Errorf("wrapped: %w", errs.ErrUnauthorized), wantStatus: http.StatusUnauthorized},
		{name: "database", err: fmt.Errorf("wrapped: %w", errs.ErrDatabase), wantStatus: http.StatusInternalServerError},
		{name: "internal", err: fmt.Errorf("wrapped: %w", errs.ErrInternal), wantStatus: http.StatusInternalServerError},
		{name: "external service", err: fmt.Errorf("wrapped: %w", errs.ErrExternalService), wantStatus: http.StatusServiceUnavailable},
		{name: "chat connection", err: fmt.Errorf("wrapped: %w", errs.ErrChatConnection), wantStatus: http.StatusForbidden},
		{name: "too many requests", err: fmt.Errorf("wrapped: %w", errs.ErrTooManyRequests), wantStatus: http.StatusTooManyRequests},
		{name: "too many connections", err: fmt.Errorf("wrapped: %w", errs.ErrTooManyOpenConnections), wantStatus: http.StatusTooManyRequests},
		{name: "deadline", err: context.DeadlineExceeded, wantStatus: http.StatusGatewayTimeout},
		{name: "unknown", err: errors.New("boom"), wantStatus: http.StatusInternalServerError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, _ := mapError(tt.err)
			require.Equal(t, tt.wantStatus, status)
		})
	}
}

func TestErrorKind(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "nil", err: nil, want: ""},
		{name: "deadline", err: context.DeadlineExceeded, want: "timeout"},
		{name: "chat not found", err: errs.ErrChatNotFound, want: "chat_not_found"},
		{name: "user not found", err: errs.ErrUserNotFound, want: "user_not_found"},
		{name: "message not found", err: errs.ErrMsgNotFound, want: "message_not_found"},
		{name: "invalid request", err: errs.ErrInvalidRequest, want: "invalid_request"},
		{name: "invalid action", err: errs.ErrInvalidAction, want: "invalid_action"},
		{name: "forbidden", err: errs.ErrForbidden, want: "forbidden"},
		{name: "unauthorized", err: errs.ErrUnauthorized, want: "unauthorized"},
		{name: "conflict", err: errs.ErrConflict, want: "conflict"},
		{name: "rate limited", err: errs.ErrTooManyRequests, want: "rate_limited"},
		{name: "too many connections", err: errs.ErrTooManyOpenConnections, want: "too_many_connections"},
		{name: "chat connection", err: errs.ErrChatConnection, want: "chat_connection"},
		{name: "external service", err: errs.ErrExternalService, want: "external_service"},
		{name: "database", err: errs.ErrDatabase, want: "database"},
		{name: "unknown", err: errors.New("boom"), want: "internal"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, errorKind(tt.err))
		})
	}
}

func TestMapErrorNotFoundMessages(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "chat not found",
			err:  fmt.Errorf("%w: ID 018f95a6-8d28-7000-8000-000000000001", errs.ErrChatNotFound),
			want: "Chat not found",
		},
		{
			name: "user not found",
			err:  fmt.Errorf("%w: unknown user names: alice", errs.ErrUserNotFound),
			want: "User not found",
		},
		{
			name: "message not found",
			err:  fmt.Errorf("%w: ID 018f95a6-8d28-7000-8000-000000000002", errs.ErrMsgNotFound),
			want: "Message not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, response := mapError(tt.err)
			require.Equal(t, tt.want, response.Message)
		})
	}
}

func TestMapErrorConflictMessages(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "owner must transfer", err: errs.ErrOwnerMustTransfer, want: "OWNER_MUST_TRANSFER"},
		{name: "chat user limit", err: errs.ErrChatUserLimit, want: "Chat member limit reached"},
		{name: "personal chat leave", err: errs.ErrPersonalChatLeave, want: "Personal chat cannot be left"},
		{name: "generic conflict", err: errs.ErrConflict, want: "Conflict"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, response := mapError(tt.err)
			require.Equal(t, tt.want, response.Message)
		})
	}
}

func TestMapErrorNil(t *testing.T) {
	status, response := mapError(nil)
	require.Zero(t, status)
	require.Empty(t, response.Message)
}

func TestMapErrorHidesInternalDetails(t *testing.T) {
	_, response := mapError(fmt.Errorf("%w: SELECT secret FROM chatusers", errs.ErrDatabase))
	require.NotContains(t, response.Message, "SELECT")
	require.Equal(t, "Internal server error", response.Message)
}
