// Package event contains the profile-side representation of the
// profile-events Kafka contract.
package event

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"
)

const (
	// TopicProfileEvents is the Kafka topic carrying public profile updates.
	TopicProfileEvents = "profile-events"

	// CurrentSchemaVersion is the version of the envelope and payloads.
	CurrentSchemaVersion = 1
)

// Type identifies the payload shape and the meaning of an event.
type Type string

const (
	// TypeProfileUpdated is emitted after a public profile change.
	TypeProfileUpdated Type = "PROFILE_UPDATED"
)

var (
	ErrMalformedEnvelope        = errors.New("malformed event envelope")
	ErrUnsupportedEventType     = errors.New("unsupported event type")
	ErrUnsupportedSchemaVersion = errors.New("unsupported event schema version")
	ErrInvalidPayload           = errors.New("invalid event payload")
)

// Envelope is the common part of every event published to Kafka.
type Envelope struct {
	ID            uuid.UUID       `json:"id"`
	Type          Type            `json:"type"`
	SchemaVersion int             `json:"schema_version"`
	OccurredAt    time.Time       `json:"occurred_at"`
	Payload       json.RawMessage `json:"payload"`

	// Key is the Kafka message key. It is excluded from the wire format.
	Key string `json:"-"`
}

// ProfileUpdatedPayload is the payload of a TypeProfileUpdated event.
type ProfileUpdatedPayload struct {
	UserID    uuid.UUID `json:"user_id"`
	Login     string    `json:"login"`
	Nickname  string    `json:"nickname"`
	AvatarURL string    `json:"avatar_url"`
	Revision  int64     `json:"revision"`
}

// ProfileUpdatedMessageKey returns the Kafka key for a profile update event.
func ProfileUpdatedMessageKey(userID uuid.UUID) string {
	return "user_" + userID.String()
}

// NewProfileUpdated builds a TypeProfileUpdated event.
func NewProfileUpdated(
	userID uuid.UUID,
	login string,
	nickname string,
	avatarURL string,
	revision int64,
) (Envelope, error) {
	if userID == uuid.Nil() {
		return Envelope{}, fmt.Errorf("%w: user_id is empty", ErrInvalidPayload)
	}
	if strings.TrimSpace(login) == "" {
		return Envelope{}, fmt.Errorf("%w: login is empty", ErrInvalidPayload)
	}
	if strings.TrimSpace(nickname) == "" {
		return Envelope{}, fmt.Errorf("%w: nickname is empty", ErrInvalidPayload)
	}
	if revision <= 0 {
		return Envelope{}, fmt.Errorf("%w: revision must be positive", ErrInvalidPayload)
	}

	return newEnvelope(TypeProfileUpdated, ProfileUpdatedMessageKey(userID), ProfileUpdatedPayload{
		UserID:    userID,
		Login:     login,
		Nickname:  nickname,
		AvatarURL: avatarURL,
		Revision:  revision,
	})
}

func newEnvelope(eventType Type, key string, payload any) (Envelope, error) {
	id := uuid.NewV7()

	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, fmt.Errorf("marshal %s payload: %w", eventType, err)
	}

	return Envelope{
		ID:            id,
		Type:          eventType,
		SchemaVersion: CurrentSchemaVersion,
		OccurredAt:    time.Now().UTC(),
		Payload:       rawPayload,
		Key:           key,
	}, nil
}

// Validate checks that the envelope matches the contract and that its payload
// is valid for the declared event type.
func (e Envelope) Validate() error {
	switch {
	case e.ID == uuid.Nil():
		return fmt.Errorf("%w: id is empty", ErrMalformedEnvelope)
	case e.Type == "":
		return fmt.Errorf("%w: type is empty", ErrMalformedEnvelope)
	case e.SchemaVersion == 0:
		return fmt.Errorf("%w: schema_version is empty", ErrMalformedEnvelope)
	case e.OccurredAt.IsZero():
		return fmt.Errorf("%w: occurred_at is empty", ErrMalformedEnvelope)
	case len(e.Payload) == 0:
		return fmt.Errorf("%w: payload is empty", ErrInvalidPayload)
	case !json.Valid(e.Payload):
		return fmt.Errorf("%w: payload is not valid JSON", ErrInvalidPayload)
	}

	if e.SchemaVersion != CurrentSchemaVersion {
		return fmt.Errorf(
			"%w: got %d, want %d",
			ErrUnsupportedSchemaVersion,
			e.SchemaVersion,
			CurrentSchemaVersion,
		)
	}

	switch e.Type {
	case TypeProfileUpdated:
		var payload ProfileUpdatedPayload
		if err := e.PayloadAs(&payload); err != nil {
			return err
		}
		if payload.UserID == uuid.Nil() {
			return fmt.Errorf("%w: user_id is empty", ErrInvalidPayload)
		}
		if strings.TrimSpace(payload.Login) == "" {
			return fmt.Errorf("%w: login is empty", ErrInvalidPayload)
		}
		if strings.TrimSpace(payload.Nickname) == "" {
			return fmt.Errorf("%w: nickname is empty", ErrInvalidPayload)
		}
		if payload.Revision <= 0 {
			return fmt.Errorf("%w: revision must be positive", ErrInvalidPayload)
		}

	default:
		return fmt.Errorf("%w: %q", ErrUnsupportedEventType, e.Type)
	}

	return nil
}

// PayloadAs decodes the raw payload into dst.
func (e Envelope) PayloadAs(dst any) error {
	if len(e.Payload) == 0 {
		return fmt.Errorf("%w: payload is empty", ErrInvalidPayload)
	}

	if err := json.Unmarshal(e.Payload, dst); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidPayload, err)
	}

	return nil
}

// MarshalBinary validates the event and returns its JSON wire representation.
func (e Envelope) MarshalBinary() ([]byte, error) {
	if err := e.Validate(); err != nil {
		return nil, err
	}

	data, err := json.Marshal(e)
	if err != nil {
		return nil, fmt.Errorf("marshal event envelope: %w", err)
	}

	return data, nil
}
