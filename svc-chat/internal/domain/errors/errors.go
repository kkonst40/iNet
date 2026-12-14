package errors

import (
	"errors"
	"fmt"
)

var (
	ErrInternal        = errors.New("internal error")
	ErrChatNotFound    = errors.New("chat not found")
	ErrUserNotFound    = errors.New("user not found")
	ErrMsgNotFound     = errors.New("message not found")
	ErrInvalidRequest  = errors.New("invalid request")
	ErrForbidden       = errors.New("access forbidden")
	ErrConflict        = errors.New("conflict")
	ErrUnauthorized    = errors.New("unauthorized")
	ErrDatabase        = errors.New("DB error")
	ErrExternalService = errors.New("external service error")

	// Conflict errors with stable, client-facing meanings. They wrap ErrConflict
	// so existing errors.Is(err, ErrConflict) checks keep working.
	ErrOwnerMustTransfer = fmt.Errorf("%w: owner must transfer", ErrConflict)
	ErrChatUserLimit     = fmt.Errorf("%w: chat user limit reached", ErrConflict)
	ErrPersonalChatLeave = fmt.Errorf("%w: personal chat cannot be left", ErrConflict)

	ErrTooManyRequests        = errors.New("too many requests")
	ErrChatConnection         = errors.New("chat connection error")
	ErrTooManyOpenConnections = errors.New("too many open connections")

	ErrInvalidAction = errors.New("unknown action")
)
