package eventbus

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"
)

func TestHandleMessageLoginUpdate(t *testing.T) {
	updater := &fakeUpdater{}
	consumer := &Consumer{loginUpdater: updater}

	userID := uuid.NewV7()
	payload, err := json.Marshal(loginUpdatePayload{
		UserID:       userID,
		Login:        "new_login",
		LoginVersion: 7,
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	envelope, err := json.Marshal(eventEnvelope{
		ID:            uuid.NewV7(),
		Type:          eventTypeLoginUpdate,
		SchemaVersion: currentSchemaVersion,
		OccurredAt:    time.Now().UTC(),
		Payload:       payload,
	})
	if err != nil {
		t.Fatalf("marshal envelope: %v", err)
	}

	if err := consumer.handleMessage(context.Background(), envelope); err != nil {
		t.Fatalf("handleMessage() error = %v", err)
	}

	if updater.userID != userID {
		t.Fatalf("updated user = %v, want %v", updater.userID, userID)
	}
	if updater.login != "new_login" {
		t.Fatalf("updated login = %q, want %q", updater.login, "new_login")
	}
	if updater.loginVersion != 7 {
		t.Fatalf("updated login version = %d, want 7", updater.loginVersion)
	}
}

func TestHandleMessageRejectsPoisonMessages(t *testing.T) {
	consumer := &Consumer{loginUpdater: &fakeUpdater{}}

	tests := []struct {
		name string
		data []byte
	}{
		{name: "malformed json", data: []byte("{")},
		{name: "unsupported type", data: envelopeJSON(t, "SOMETHING_ELSE", []byte(`{}`), 1)},
		{name: "unsupported version", data: envelopeJSON(t, string(eventTypeLoginUpdate), []byte(`{"user_id":"`+uuid.NewV7().String()+`","login":"x"}`), 2)},
		{name: "invalid payload", data: envelopeJSON(t, string(eventTypeLoginUpdate), []byte(`{}`), 1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := consumer.handleMessage(context.Background(), tt.data)
			if !errors.Is(err, errPoisonMessage) {
				t.Fatalf("handleMessage() error = %v, want errPoisonMessage", err)
			}
		})
	}
}

func TestHandleMessageReturnsTransientError(t *testing.T) {
	wantErr := errors.New("database is down")
	consumer := &Consumer{loginUpdater: &fakeUpdater{err: wantErr}}

	data := envelopeJSON(
		t,
		string(eventTypeLoginUpdate),
		[]byte(`{"user_id":"`+uuid.NewV7().String()+`","login":"x"}`),
		1,
	)

	err := consumer.handleMessage(context.Background(), data)
	if !errors.Is(err, wantErr) {
		t.Fatalf("handleMessage() error = %v, want wrapped %v", err, wantErr)
	}
	if errors.Is(err, errPoisonMessage) {
		t.Fatal("transient error must not be classified as poison")
	}
}

type fakeUpdater struct {
	userID       uuid.UUID
	login        string
	loginVersion int64
	err          error
}

func (u *fakeUpdater) UpdateLogin(
	_ context.Context,
	userID uuid.UUID,
	login string,
	loginVersion int64,
) error {
	if u.err != nil {
		return u.err
	}
	u.userID = userID
	u.login = login
	u.loginVersion = loginVersion
	return nil
}

func envelopeJSON(t *testing.T, typ string, payload []byte, version int) []byte {
	t.Helper()

	data, err := json.Marshal(eventEnvelope{
		ID:            uuid.NewV7(),
		Type:          eventType(typ),
		SchemaVersion: version,
		OccurredAt:    time.Now().UTC(),
		Payload:       payload,
	})
	if err != nil {
		t.Fatalf("marshal envelope: %v", err)
	}

	return data
}
