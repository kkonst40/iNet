package event_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

func TestEventTypeContract(t *testing.T) {
	expected := map[event.EventType]string{
		event.CreateMsg:      "CREATE_MESSAGE",
		event.UpdateMsg:      "UPDATE_MESSAGE",
		event.DeleteMsg:      "DELETE_MESSAGE",
		event.CreateChat:     "CREATE_CHAT",
		event.UpdateChat:     "UPDATE_CHAT",
		event.DeleteChat:     "DELETE_CHAT",
		event.CreateChatUser: "CREATE_CHATUSER",
		event.UpdateChatUser: "UPDATE_CHATUSER",
		event.DeleteChatUser: "DELETE_CHATUSER",
	}

	for eventType, value := range expected {
		require.Equal(t, value, string(eventType))
	}
}

func TestEventPayloadJSONContract(t *testing.T) {
	userID := testutil.UserID
	otherID := testutil.OtherUserID

	tests := []struct {
		name    string
		payload any
		want    map[string]any
	}{
		{
			name: "create message",
			payload: event.CreateMsgEvent{
				MsgID: testutil.MessageID, UserID: userID, UserName: "alice", Text: "hello",
			},
			want: map[string]any{
				"msg_id": testutil.MessageID.String(), "user_id": userID.String(), "user_name": "alice", "text": "hello",
			},
		},
		{
			name: "create message with reply",
			payload: event.CreateMsgEvent{
				MsgID: testutil.MessageID, UserID: userID, UserName: "alice", Text: "hello",
				ReplyTo: &event.ReplyToMsgEvent{
					MsgID: testutil.MessageID, UserID: otherID, UserName: "bob", Text: "original",
				},
			},
			want: map[string]any{
				"msg_id": testutil.MessageID.String(), "user_id": userID.String(), "user_name": "alice", "text": "hello",
				"reply_to": map[string]any{
					"msg_id": testutil.MessageID.String(), "user_id": otherID.String(),
					"user_name": "bob", "text": "original",
				},
			},
		},
		{
			name: "create forwarded message",
			payload: event.CreateMsgEvent{
				MsgID: testutil.MessageID, UserID: userID, UserName: "alice", Text: "hello",
				ForwardedFrom: &event.ForwardedFromMsgEvent{UserID: otherID, UserName: "bob"},
			},
			want: map[string]any{
				"msg_id": testutil.MessageID.String(), "user_id": userID.String(), "user_name": "alice", "text": "hello",
				"forwarded_from": map[string]any{
					"user_id": otherID.String(), "user_name": "bob",
				},
			},
		},
		{
			name:    "update message",
			payload: event.UpdateMsgEvent{MsgID: testutil.MessageID, Text: "edited"},
			want:    map[string]any{"msg_id": testutil.MessageID.String(), "text": "edited"},
		},
		{
			name:    "delete message",
			payload: event.DeleteMsgEvent{MsgID: testutil.MessageID},
			want:    map[string]any{"msg_id": testutil.MessageID.String()},
		},
		{
			name: "create user",
			payload: event.CreateChatUserEvent{
				UserID: userID, UserName: "alice", NewUserID: otherID, NewUserName: "bob",
			},
			want: map[string]any{
				"user_id": userID.String(), "user_name": "alice",
				"new_user_id": otherID.String(), "new_user_name": "bob",
			},
		},
		{
			name: "delete user",
			payload: event.DeleteChatUserEvent{
				UserID: userID, UserName: "alice", DeletedUserID: otherID, DeletedUserName: "bob",
			},
			want: map[string]any{
				"user_id": userID.String(), "user_name": "alice",
				"deleted_user_id": otherID.String(), "deleted_user_name": "bob",
			},
		},
		{
			name:    "create chat",
			payload: event.CreateChatEvent{Name: "team"},
			want:    map[string]any{"name": "team"},
		},
		{
			name:    "update chat",
			payload: event.UpdateChatEvent{Name: "renamed"},
			want:    map[string]any{"name": "renamed"},
		},
		{
			name:    "delete chat",
			payload: event.DeleteChatEvent{UserID: userID, UserName: "alice"},
			want:    map[string]any{"user_id": userID.String(), "user_name": "alice"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.payload)
			require.NoError(t, err)

			var got map[string]any
			require.NoError(t, json.Unmarshal(data, &got))
			require.Equal(t, tt.want, got)
		})
	}
}

func TestEventWrapperJSONContract(t *testing.T) {
	chatID := testutil.ChatID
	payload := event.DeleteMsgEvent{MsgID: testutil.MessageID}
	e := testutil.NewEvent(event.DeleteMsg, chatID, payload)

	data, err := json.Marshal(e)
	require.NoError(t, err)

	var got map[string]any
	require.NoError(t, json.Unmarshal(data, &got))

	require.Equal(t, string(event.DeleteMsg), got["type"])
	require.Equal(t, chatID.String(), got["chat_id"])

	payloadMap, ok := got["payload"].(map[string]any)
	require.True(t, ok, "payload = %T, want object", got["payload"])
	require.Equal(t, testutil.MessageID.String(), payloadMap["msg_id"])
}

func TestEventUnmarshalKeepsOpaquePayload(t *testing.T) {
	raw := `{"type":"UPDATE_MESSAGE","chat_id":"` + testutil.ChatID.String() + `","payload":{"msg_id":"` + testutil.MessageID.String() + `"}}`

	var e event.Event
	require.NoError(t, json.Unmarshal([]byte(raw), &e))
	require.Equal(t, event.UpdateMsg, e.Type)
	require.Equal(t, testutil.ChatID, e.ChatID)
	require.IsType(t, map[string]any{}, e.Payload)
}
