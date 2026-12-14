package eventbus

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/kkonst40/svc-feed/internal/domain/model"
)

type fakeUserInfoCache struct {
	infos     map[uuid.UUID]model.UserInfo
	upsertErr error
}

func (f *fakeUserInfoCache) GetUserInfos(context.Context, []uuid.UUID) (map[uuid.UUID]model.UserInfo, error) {
	return f.infos, nil
}

func (f *fakeUserInfoCache) UpsertUserInfos(_ context.Context, infos map[uuid.UUID]model.UserInfo) error {
	if f.upsertErr != nil {
		return f.upsertErr
	}
	if f.infos == nil {
		f.infos = make(map[uuid.UUID]model.UserInfo)
	}
	for id, info := range infos {
		f.infos[id] = info
	}
	return nil
}

func TestHandleMessageProfileUpdated(t *testing.T) {
	t.Parallel()

	userID := uuid.MustParse("0197c1a2-7d3f-7c4b-9a11-3f4f6c8a2b10")
	payload, err := json.Marshal(profileUpdatedPayload{
		UserID:    userID,
		Login:     "alice",
		Nickname:  "Alice",
		AvatarURL: "/media/alice_avatar.png",
		Revision:  7,
	})
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}

	data, err := json.Marshal(eventEnvelope{
		ID:            uuid.New(),
		Type:          eventTypeProfileUpdated,
		SchemaVersion: currentSchemaVersion,
		OccurredAt:    time.Now().UTC(),
		Payload:       payload,
	})
	if err != nil {
		t.Fatalf("marshal envelope: %v", err)
	}

	cache := &fakeUserInfoCache{}
	consumer := &Consumer{userInfoCache: cache}

	if err := consumer.handleMessage(context.Background(), data); err != nil {
		t.Fatalf("handleMessage() error = %v", err)
	}

	info := cache.infos[userID]
	if info.Login != "alice" ||
		info.Nickname != "Alice" ||
		info.AvatarURL != "/media/alice_avatar.png" ||
		info.Revision != 7 {
		t.Fatalf("cache info = %+v", info)
	}
}

func TestHandleMessageMalformedIsPoison(t *testing.T) {
	t.Parallel()

	consumer := &Consumer{userInfoCache: &fakeUserInfoCache{}}

	err := consumer.handleMessage(context.Background(), []byte(`{"id":`))
	if !errors.Is(err, errPoisonMessage) {
		t.Fatalf("error = %v, want poison message", err)
	}
}
