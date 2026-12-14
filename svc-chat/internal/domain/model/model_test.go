package model_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

func TestRolePriority(t *testing.T) {
	tests := []struct {
		role model.Role
		want int
	}{
		{role: model.Common, want: 0},
		{role: model.Admin, want: 1},
		{role: model.Owner, want: 2},
		{role: model.Role("unknown"), want: 0},
	}

	for _, tt := range tests {
		require.Equal(t, tt.want, model.RolePriority[tt.role])
	}
}

func TestRoleConstants(t *testing.T) {
	require.Equal(t, model.Role("common"), model.Common)
	require.Equal(t, model.Role("admin"), model.Admin)
	require.Equal(t, model.Role("owner"), model.Owner)
}

func TestChatFilterConstants(t *testing.T) {
	require.Equal(t, model.ChatFilter("all"), model.AllChats)
	require.Equal(t, model.ChatFilter("personal"), model.PersonalChats)
	require.Equal(t, model.ChatFilter("group"), model.GroupChats)
}

func TestFixtures(t *testing.T) {
	chatUser := testutil.NewChatUser(testutil.UserID, testutil.ChatID, model.Admin)
	require.Equal(t, testutil.UserID, chatUser.ID)
	require.Equal(t, testutil.ChatID, chatUser.ChatID)
	require.Equal(t, model.Admin, chatUser.Role)

	chat := testutil.NewChat(testutil.ChatID, "team", true)
	require.Equal(t, testutil.ChatID, chat.ID)
	require.Equal(t, "team", chat.Name)
	require.True(t, chat.IsGroup)
	require.False(t, chat.LastMessageAt.IsZero())

	message := testutil.NewMessage(testutil.MessageID, testutil.UserID, testutil.ChatID, "hello")
	require.Equal(t, testutil.MessageID, message.ID)
	require.Equal(t, testutil.UserID, message.UserID)
	require.Equal(t, testutil.ChatID, message.ChatID)
	require.Equal(t, "hello", message.Text)
	require.False(t, message.CreatedAt.IsZero())
}
