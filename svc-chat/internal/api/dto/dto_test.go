package dto_test

import (
	"encoding/json"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/api/dto"
	"github.com/kkonst40/svc-chat/internal/api/handler"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

func TestChatResponseJSONTags(t *testing.T) {
	createdAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	data, err := json.Marshal(dto.GetChatResponse{
		ID:            testutil.ChatID,
		Name:          "team",
		IsGroup:       true,
		LastMessageAt: createdAt,
	})
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(data, &got))
	for _, key := range []string{"id", "name", "is_group", "last_message_at"} {
		require.Contains(t, got, key)
	}
}

func TestChatResponseInterlocutorID(t *testing.T) {
	interlocutorID := testutil.OtherUserID
	data, err := json.Marshal(dto.GetChatResponse{
		ID:             testutil.ChatID,
		Name:           "bob",
		InterlocutorID: &interlocutorID,
	})
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(data, &got))
	require.Equal(t, interlocutorID.String(), got["interlocutor_id"])
}

func TestChatsResponseEmptySliceIsArray(t *testing.T) {
	data, err := json.Marshal(dto.GetChatsResponse{Chats: []dto.GetChatResponse{}})
	require.NoError(t, err)
	require.JSONEq(t, `{"chats":[]}`, string(data))
}

func TestMessageResponseJSONTags(t *testing.T) {
	data, err := json.Marshal(dto.GetMessageResponse{
		ID:        testutil.MessageID,
		UserID:    testutil.UserID,
		UserName:  "alice",
		ChatID:    testutil.ChatID,
		Text:      "hello",
		CreatedAt: testutil.FixtureTime,
		ReplyTo: &dto.ReplyToMessageResponse{
			ID:       testutil.MessageID,
			UserID:   testutil.OtherUserID,
			UserName: "bob",
			Text:     "original",
		},
		ForwardedFrom: &dto.ForwardedFromResponse{
			UserID:   testutil.OtherUserID,
			UserName: "bob",
		},
	})
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(data, &got))
	for _, key := range []string{"id", "user_id", "user_name", "chat_id", "text", "created_at", "reply_to", "forwarded_from"} {
		require.Contains(t, got, key)
	}
}

func TestCreateMessageRequestReplyTo(t *testing.T) {
	raw := `{"text":"hello","reply_to_message_id":"` + testutil.MessageID.String() + `"}`

	var req dto.CreateMessageRequest
	require.NoError(t, json.Unmarshal([]byte(raw), &req))
	require.NotNil(t, req.ReplyToMessageID)
	require.Equal(t, testutil.MessageID, *req.ReplyToMessageID)
}

func TestForwardMessageRequest(t *testing.T) {
	raw := `{"message_id":"` + testutil.MessageID.String() + `"}`

	var req dto.ForwardMessageRequest
	require.NoError(t, json.Unmarshal([]byte(raw), &req))
	require.NotNil(t, req.MessageID)
	require.Equal(t, testutil.MessageID, *req.MessageID)
}

func TestRequestValidation(t *testing.T) {
	validate := handler.NewValidator()

	tests := []struct {
		name    string
		value   any
		wantErr bool
	}{
		{
			name:  "valid group chat",
			value: dto.CreateGroupChatRequest{Name: "team", UserNames: []string{"alice"}},
		},
		{
			name:    "group chat without name",
			value:   dto.CreateGroupChatRequest{UserNames: []string{"alice"}},
			wantErr: true,
		},
		{
			name:    "group chat without users",
			value:   dto.CreateGroupChatRequest{Name: "team"},
			wantErr: true,
		},
		{
			name:  "valid personal chat",
			value: dto.CreatePersonalChatRequest{UserName: "alice"},
		},
		{
			name:    "personal chat without user",
			value:   dto.CreatePersonalChatRequest{},
			wantErr: true,
		},
		{
			name:  "valid message",
			value: dto.CreateMessageRequest{Text: "hello"},
		},
		{
			name:  "empty message is valid at DTO level",
			value: dto.CreateMessageRequest{},
		},
		{
			name: "too many attachments",
			value: dto.CreateMessageRequest{
				AttachmentIDs: make([]uuid.UUID, 6),
			},
			wantErr: true,
		},
		{
			name:  "valid role",
			value: dto.UpdateChatUserRoleRequest{Role: model.Admin},
		},
		{
			name:    "empty role",
			value:   dto.UpdateChatUserRoleRequest{},
			wantErr: true,
		},
		{
			name:  "valid add users",
			value: dto.AddChatUsersRequest{UserNames: []string{"alice"}},
		},
		{
			name:    "add users without names",
			value:   dto.AddChatUsersRequest{},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validate.Struct(tt.value)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestChatUserResponseJSONTags(t *testing.T) {
	data, err := json.Marshal(dto.GetChatUserResponse{
		ID:       testutil.UserID,
		ChatID:   testutil.ChatID,
		UserName: "alice",
		Role:     string(model.Owner),
	})
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(data, &got))
	require.Equal(t, "owner", got["role"])
	require.Equal(t, "alice", got["user_name"])
	require.Equal(t, testutil.ChatID.String(), got["chat_id"])
}
