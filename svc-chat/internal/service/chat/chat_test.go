package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/observability/logger"
	"github.com/kkonst40/svc-chat/internal/repository"
)

type fakeChatRepository struct {
	chats     map[uuid.UUID]model.Chat
	userChats []model.Chat

	updateNameCalls int
	updateNameErr   error
	deleteChatCalls int
	deleteChatErr   error
}

func newFakeChatRepository(chats ...model.Chat) *fakeChatRepository {
	repo := &fakeChatRepository{
		chats: make(map[uuid.UUID]model.Chat, len(chats)),
	}
	for _, chat := range chats {
		repo.chats[chat.ID] = chat
	}

	return repo
}

func (r *fakeChatRepository) GetChat(_ context.Context, chatID uuid.UUID) (model.Chat, error) {
	chat, ok := r.chats[chatID]
	if !ok {
		return model.Chat{}, repository.ErrNotFound
	}

	return chat, nil
}

func (r *fakeChatRepository) GetUserChats(context.Context, uuid.UUID, model.ChatFilter) ([]model.Chat, error) {
	return r.userChats, nil
}

func (r *fakeChatRepository) CreateGroupChat(context.Context, *model.Chat, uuid.UUID, []uuid.UUID) error {
	return nil
}

func (r *fakeChatRepository) CreatePersonalChat(context.Context, *model.Chat, uuid.UUID, uuid.UUID) error {
	return nil
}

func (r *fakeChatRepository) UpdateChatName(context.Context, uuid.UUID, string) error {
	r.updateNameCalls++

	return r.updateNameErr
}

func (r *fakeChatRepository) DeleteChat(context.Context, uuid.UUID) error {
	r.deleteChatCalls++

	return r.deleteChatErr
}

func (r *fakeChatRepository) DeletePersonalChat(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}

func (r *fakeChatRepository) GetChatMediaLinks(
	_ context.Context,
	_ uuid.UUID,
) ([]model.ChatMediaLink, error) {
	return nil, nil
}

func (r *fakeChatRepository) ChatExists(_ context.Context, chatID uuid.UUID) (bool, error) {
	_, ok := r.chats[chatID]

	return ok, nil
}

type fakeChatUserService struct {
	users         map[uuid.UUID]map[uuid.UUID]model.ChatUser
	logins        map[uuid.UUID]string
	userIDs       map[string]uuid.UUID
	interlocutors map[uuid.UUID]uuid.UUID
}

func newFakeChatUserService() *fakeChatUserService {
	return &fakeChatUserService{
		users:         make(map[uuid.UUID]map[uuid.UUID]model.ChatUser),
		logins:        make(map[uuid.UUID]string),
		userIDs:       make(map[string]uuid.UUID),
		interlocutors: make(map[uuid.UUID]uuid.UUID),
	}
}

func (s *fakeChatUserService) addChatUser(user model.ChatUser) {
	if _, ok := s.users[user.ChatID]; !ok {
		s.users[user.ChatID] = make(map[uuid.UUID]model.ChatUser)
	}
	s.users[user.ChatID][user.ID] = user
}

func (s *fakeChatUserService) GetChatUser(_ context.Context, chatID, userID uuid.UUID) (model.ChatUser, error) {
	chatUsers, ok := s.users[chatID]
	if !ok {
		return model.ChatUser{}, repository.ErrNotFound
	}

	user, ok := chatUsers[userID]
	if !ok {
		return model.ChatUser{}, repository.ErrNotFound
	}

	return user, nil
}

func (s *fakeChatUserService) GetChatUserIDs(_ context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	ids := make([]uuid.UUID, 0, len(s.users[chatID]))
	for userID := range s.users[chatID] {
		ids = append(ids, userID)
	}

	return ids, nil
}

func (s *fakeChatUserService) GetUserIDs(context.Context, []string) (map[string]uuid.UUID, error) {
	return s.userIDs, nil
}

func (s *fakeChatUserService) GetUserInfos(context.Context, []uuid.UUID) (map[uuid.UUID]model.UserInfo, error) {
	result := make(map[uuid.UUID]model.UserInfo, len(s.logins))
	for id, login := range s.logins {
		result[id] = model.UserInfo{ID: id, Login: login, Nickname: login}
	}
	return result, nil
}

func (s *fakeChatUserService) GetPersonalChatsInterlocutors(context.Context, uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	return s.interlocutors, nil
}

func (s *fakeChatUserService) AddChatUsers(context.Context, uuid.UUID, []string, uuid.UUID) error {
	return nil
}

type publishedEvent struct {
	event   event.Event
	userIDs []uuid.UUID
}

type fakeDispatcher struct {
	events         []publishedEvent
	panicOnPublish bool
}

func (d *fakeDispatcher) Publish(e event.Event, userIDs ...uuid.UUID) {
	if d.panicOnPublish {
		panic("publish panic")
	}

	d.events = append(d.events, publishedEvent{event: e, userIDs: append([]uuid.UUID(nil), userIDs...)})
}

func captureAuditLogger(t *testing.T) *bytes.Buffer {
	t.Helper()

	var buf bytes.Buffer
	log, err := logger.New("prod", "", &buf)
	require.NoError(t, err)

	previous := slog.Default()
	slog.SetDefault(log)
	t.Cleanup(func() {
		slog.SetDefault(previous)
	})

	return &buf
}

func auditEntries(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()

	result := make([]map[string]any, 0)
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}

		var entry map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &entry), "log line is not valid JSON: %q", line)
		if entry["audit"] == true {
			result = append(result, entry)
		}
	}

	return result
}

func TestGetUserChatsSetsInterlocutorForPersonalChats(t *testing.T) {
	requesterID := uuid.NewV7()
	peerID := uuid.NewV7()
	personalChatID := uuid.NewV7()
	groupChatID := uuid.NewV7()

	repo := newFakeChatRepository()
	repo.userChats = []model.Chat{
		{ID: personalChatID, IsGroup: false},
		{ID: groupChatID, Name: "team", IsGroup: true},
	}

	chatUserService := newFakeChatUserService()
	chatUserService.interlocutors[personalChatID] = peerID
	chatUserService.logins[peerID] = "bob"

	service := New(repo, chatUserService, &fakeDispatcher{})
	chats, err := service.GetUserChats(context.Background(), requesterID, model.AllChats)
	require.NoError(t, err)
	require.Len(t, chats, 2)

	require.Equal(t, "bob", chats[0].Name)
	require.NotNil(t, chats[0].InterlocutorID)
	require.Equal(t, peerID, *chats[0].InterlocutorID)
	require.Nil(t, chats[1].InterlocutorID)
}

func TestChatMutationsEmitAuditEvents(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000600")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000601")
	memberID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000602")
	requestID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000603")

	t.Run("create group chat", func(t *testing.T) {
		buf := captureAuditLogger(t)
		repo := newFakeChatRepository()
		chatUserService := newFakeChatUserService()
		chatUserService.userIDs["alice"] = memberID
		service := New(repo, chatUserService, &fakeDispatcher{})

		ctx := logger.ContextWithRequestID(context.Background(), requestID)
		_, err := service.CreateGroupChat(ctx, "secret group name", []string{"alice"}, requesterID)
		require.NoError(t, err)

		entries := auditEntries(t, buf)
		require.Len(t, entries, 1)

		entry := entries[0]
		require.Equal(t, "chat.created", entry["action"])
		require.Equal(t, requesterID.String(), entry["actor_id"])
		require.Equal(t, requestID.String(), entry["request_id"])
		require.NotContains(t, buf.String(), "secret group name")
		require.NotContains(t, buf.String(), "alice")
	})

	t.Run("create personal chat", func(t *testing.T) {
		buf := captureAuditLogger(t)
		repo := newFakeChatRepository()
		chatUserService := newFakeChatUserService()
		chatUserService.userIDs["alice"] = memberID
		service := New(repo, chatUserService, &fakeDispatcher{})

		_, err := service.CreatePersonalChat(context.Background(), requesterID, "alice")
		require.NoError(t, err)

		entries := auditEntries(t, buf)
		require.Len(t, entries, 1)
		require.Equal(t, "chat.created", entries[0]["action"])
		require.Equal(t, memberID.String(), entries[0]["target_id"])
		require.NotContains(t, buf.String(), "alice")
	})

	t.Run("rename and delete chat", func(t *testing.T) {
		buf := captureAuditLogger(t)
		repo := newFakeChatRepository(model.Chat{ID: chatID, IsGroup: true})
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Owner})
		service := New(repo, chatUserService, &fakeDispatcher{})

		require.NoError(t, service.UpdateChatName(context.Background(), chatID, "new secret name", requesterID))
		require.NoError(t, service.DeleteChat(context.Background(), chatID, requesterID))

		entries := auditEntries(t, buf)
		require.Len(t, entries, 2)
		require.Equal(t, "chat.renamed", entries[0]["action"])
		require.Equal(t, "chat.deleted", entries[1]["action"])
		require.NotContains(t, buf.String(), "new secret name")
	})
}

func TestChatAuditIsWrittenBeforeDispatcherPanic(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000604")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000605")

	buf := captureAuditLogger(t)

	repo := newFakeChatRepository(model.Chat{ID: chatID, IsGroup: true})
	chatUserService := newFakeChatUserService()
	chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Admin})
	dispatcher := &fakeDispatcher{panicOnPublish: true}
	service := New(repo, chatUserService, dispatcher)

	require.Panics(t, func() {
		_ = service.UpdateChatName(context.Background(), chatID, "secret chat name", requesterID)
	})

	entries := auditEntries(t, buf)
	require.Len(t, entries, 1)
	require.Equal(t, "chat.renamed", entries[0]["action"])
	require.NotContains(t, buf.String(), "secret chat name")
}

func TestUpdateChatNameAccess(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000200")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000201")

	tests := []struct {
		name        string
		chatExists  bool
		isMember    bool
		role        model.Role
		wantErr     error
		wantUpdated bool
	}{
		{name: "missing chat", chatExists: false, wantErr: errs.ErrChatNotFound},
		{name: "non-member", chatExists: true, wantErr: errs.ErrChatNotFound},
		{name: "common member", chatExists: true, isMember: true, role: model.Common, wantErr: errs.ErrForbidden},
		{name: "admin member", chatExists: true, isMember: true, role: model.Admin, wantUpdated: true},
		{name: "owner member", chatExists: true, isMember: true, role: model.Owner, wantUpdated: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var chats []model.Chat
			if tt.chatExists {
				chats = append(chats, model.Chat{ID: chatID, IsGroup: true})
			}
			repo := newFakeChatRepository(chats...)
			chatUserService := newFakeChatUserService()
			if tt.isMember {
				chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: tt.role})
			}
			service := New(repo, chatUserService, &fakeDispatcher{})

			err := service.UpdateChatName(context.Background(), chatID, "new name", requesterID)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Zero(t, repo.updateNameCalls)
				return
			}

			require.NoError(t, err)
			require.True(t, tt.wantUpdated, "test case does not expect an update")
			require.Equal(t, 1, repo.updateNameCalls)
		})
	}
}

func TestDeleteChatAccess(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000210")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000211")
	otherID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000212")

	tests := []struct {
		name        string
		chatExists  bool
		isMember    bool
		role        model.Role
		wantErr     error
		wantDeleted bool
	}{
		{name: "missing chat", chatExists: false, wantErr: errs.ErrChatNotFound},
		{name: "non-member", chatExists: true, wantErr: errs.ErrChatNotFound},
		{name: "common member", chatExists: true, isMember: true, role: model.Common, wantErr: errs.ErrForbidden},
		{name: "admin member", chatExists: true, isMember: true, role: model.Admin, wantErr: errs.ErrForbidden},
		{name: "owner member", chatExists: true, isMember: true, role: model.Owner, wantDeleted: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var chats []model.Chat
			if tt.chatExists {
				chats = append(chats, model.Chat{ID: chatID, IsGroup: true})
			}
			repo := newFakeChatRepository(chats...)
			chatUserService := newFakeChatUserService()
			if tt.isMember {
				chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: tt.role})
				chatUserService.addChatUser(model.ChatUser{ID: otherID, ChatID: chatID, Role: model.Common})
			}
			dispatcher := &fakeDispatcher{}
			service := New(repo, chatUserService, dispatcher)

			err := service.DeleteChat(context.Background(), chatID, requesterID)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Zero(t, repo.deleteChatCalls)
				require.Empty(t, dispatcher.events)
				return
			}

			require.NoError(t, err)
			require.True(t, tt.wantDeleted, "test case does not expect deletion")
			require.Equal(t, 1, repo.deleteChatCalls)
			require.Len(t, dispatcher.events, 1)
			require.Equal(t, event.DeleteChat, dispatcher.events[0].event.Type)
		})
	}
}
