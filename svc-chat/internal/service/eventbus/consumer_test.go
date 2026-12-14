package eventbus

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/domain/model"
)

type fakeUserInfoCache struct {
	infos     map[uuid.UUID]model.UserInfo
	upsertErr error
	getErr    error
}

func (f *fakeUserInfoCache) GetUserInfos(context.Context, []uuid.UUID) (map[uuid.UUID]model.UserInfo, error) {
	return f.infos, f.getErr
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

func newTestProfileUpdated(
	t *testing.T,
	userID uuid.UUID,
	login string,
	nickname string,
	avatarURL string,
	revision int64,
) eventEnvelope {
	t.Helper()

	payload, err := json.Marshal(profileUpdatedPayload{
		UserID:    userID,
		Login:     login,
		Nickname:  nickname,
		AvatarURL: avatarURL,
		Revision:  revision,
	})
	require.NoError(t, err)

	return eventEnvelope{
		ID:            uuid.New(),
		Type:          eventTypeProfileUpdated,
		SchemaVersion: currentSchemaVersion,
		OccurredAt:    time.Now().UTC(),
		Payload:       payload,
	}
}

func mustMarshal(t *testing.T, envelope eventEnvelope) []byte {
	t.Helper()

	data, err := json.Marshal(envelope)
	require.NoError(t, err)
	return data
}

func TestHandleMessageProfileUpdated(t *testing.T) {
	t.Parallel()

	userID := uuid.MustParse("0197c1a2-7d3f-7c4b-9a11-3f4f6c8a2b10")
	data := mustMarshal(t, newTestProfileUpdated(t, userID, "alice", "Alice", "/media/alice.png", 7))

	cache := &fakeUserInfoCache{}
	consumer := &Consumer{userInfoCache: cache}

	require.NoError(t, consumer.handleMessage(context.Background(), data))
	require.Equal(t, "alice", cache.infos[userID].Login)
	require.Equal(t, "Alice", cache.infos[userID].Nickname)
	require.Equal(t, "/media/alice.png", cache.infos[userID].AvatarURL)
	require.Equal(t, int64(7), cache.infos[userID].Revision)
}

func TestHandleMessageMalformedIsPoison(t *testing.T) {
	t.Parallel()

	cache := &fakeUserInfoCache{}
	consumer := &Consumer{userInfoCache: cache}

	err := consumer.handleMessage(context.Background(), []byte(`{"id":`))
	require.ErrorIs(t, err, errPoisonMessage)
}

func TestHandleMessageCacheFailureIsTransient(t *testing.T) {
	t.Parallel()

	data := mustMarshal(t, newTestProfileUpdated(t, uuid.New(), "alice", "Alice", "", 1))
	consumer := &Consumer{
		userInfoCache: &fakeUserInfoCache{upsertErr: errors.New("redis unavailable")},
	}

	err := consumer.handleMessage(context.Background(), data)
	require.Error(t, err)
	require.NotErrorIs(t, err, errPoisonMessage)
}
