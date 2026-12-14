package eventbus

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"
)

// svc-sso is the producer of these events. The descriptive contract lives
// in docs/user-events.md; every consumer keeps its own wire representation so
// services do not depend on an external Go module.
const (
	topicUserEvents      = "user-events"
	currentSchemaVersion = 1
)

type eventType string

const (
	eventTypeLoginUpdate eventType = "LOGIN_UPDATE"
)

var (
	errMalformedEnvelope        = errors.New("malformed event envelope")
	errUnsupportedEventType     = errors.New("unsupported event type")
	errUnsupportedSchemaVersion = errors.New("unsupported event schema version")
	errInvalidPayload           = errors.New("invalid event payload")
)

type eventEnvelope struct {
	ID            uuid.UUID       `json:"id"`
	Type          eventType       `json:"type"`
	SchemaVersion int             `json:"schema_version"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Payload       json.RawMessage `json:"payload"`
}

type loginUpdatePayload struct {
	UserID       uuid.UUID `json:"user_id"`
	Login        string    `json:"login"`
	LoginVersion int64     `json:"login_version,omitempty"`
}

func (e eventEnvelope) validate() error {
	switch {
	case e.ID == uuid.Nil():
		return fmt.Errorf("%w: id is empty", errMalformedEnvelope)
	case e.Type == "":
		return fmt.Errorf("%w: type is empty", errMalformedEnvelope)
	case e.SchemaVersion == 0:
		return fmt.Errorf("%w: schema_version is empty", errMalformedEnvelope)
	case e.OccurredAt.IsZero():
		return fmt.Errorf("%w: occurred_at is empty", errMalformedEnvelope)
	case len(e.Payload) == 0:
		return fmt.Errorf("%w: payload is empty", errInvalidPayload)
	case !json.Valid(e.Payload):
		return fmt.Errorf("%w: payload is not valid JSON", errInvalidPayload)
	}

	if e.SchemaVersion != currentSchemaVersion {
		return fmt.Errorf(
			"%w: got %d, want %d",
			errUnsupportedSchemaVersion,
			e.SchemaVersion,
			currentSchemaVersion,
		)
	}

	switch e.Type {
	case eventTypeLoginUpdate:
		var payload loginUpdatePayload
		if err := e.payloadAs(&payload); err != nil {
			return err
		}
		if payload.UserID == uuid.Nil() {
			return fmt.Errorf("%w: user_id is empty", errInvalidPayload)
		}
		if strings.TrimSpace(payload.Login) == "" {
			return fmt.Errorf("%w: login is empty", errInvalidPayload)
		}
		if payload.LoginVersion < 0 {
			return fmt.Errorf("%w: login_version must not be negative", errInvalidPayload)
		}

	default:
		return fmt.Errorf("%w: %q", errUnsupportedEventType, e.Type)
	}

	return nil
}

func (e eventEnvelope) payloadAs(dst any) error {
	if len(e.Payload) == 0 {
		return fmt.Errorf("%w: payload is empty", errInvalidPayload)
	}

	if err := json.Unmarshal(e.Payload, dst); err != nil {
		return fmt.Errorf("%w: %w", errInvalidPayload, err)
	}

	return nil
}

func decodeEvent(data []byte) (eventEnvelope, error) {
	var envelope eventEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return eventEnvelope{}, fmt.Errorf("%w: %w", errMalformedEnvelope, err)
	}

	if err := envelope.validate(); err != nil {
		return eventEnvelope{}, err
	}

	return envelope, nil
}
