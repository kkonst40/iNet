package chatuser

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

type chatUserKey struct {
	chatID uuid.UUID
	userID uuid.UUID
}

type fakeChatUserRepository struct {
	users map[chatUserKey]model.ChatUser

	addUsersCalls  int
	addedUserIDs   []uuid.UUID
	addUsersErr    error
	deleteCalls    int
	deleteUserErr  error
	updateRoleCall int
	updatedRole    model.Role
	updateRoleErr  error
}

func newFakeChatUserRepository(users ...model.ChatUser) *fakeChatUserRepository {
	repo := &fakeChatUserRepository{
		users: make(map[chatUserKey]model.ChatUser, len(users)),
	}
	for _, user := range users {
		repo.users[chatUserKey{chatID: user.ChatID, userID: user.ID}] = user
	}

	return repo
}

func (r *fakeChatUserRepository) GetChatUser(_ context.Context, chatID, userID uuid.UUID) (model.ChatUser, error) {
	user, ok := r.users[chatUserKey{chatID: chatID, userID: userID}]
	if !ok {
		return model.ChatUser{}, repository.ErrNotFound
	}

	return user, nil
}

func (r *fakeChatUserRepository) GetChatUsers(_ context.Context, chatID uuid.UUID) ([]model.ChatUser, error) {
	users := make([]model.ChatUser, 0)
	for key, user := range r.users {
		if key.chatID == chatID {
			users = append(users, user)
		}
	}

	return users, nil
}

func (r *fakeChatUserRepository) GetChatUserIDs(_ context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	userIDs := make([]uuid.UUID, 0)
	for key := range r.users {
		if key.chatID == chatID {
			userIDs = append(userIDs, key.userID)
		}
	}

	return userIDs, nil
}

func (r *fakeChatUserRepository) GetPersonalChatsInterlocutors(context.Context, uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	return map[uuid.UUID]uuid.UUID{}, nil
}

func (r *fakeChatUserRepository) AddChatUsers(_ context.Context, chatID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	r.addUsersCalls++
	if r.addUsersErr != nil {
		return nil, r.addUsersErr
	}

	addedIDs := make([]uuid.UUID, 0, len(userIDs))
	for _, userID := range userIDs {
		key := chatUserKey{chatID: chatID, userID: userID}
		if _, ok := r.users[key]; ok {
			continue
		}
		r.users[key] = model.ChatUser{ID: userID, ChatID: chatID, Role: model.Common}
		addedIDs = append(addedIDs, userID)
	}
	r.addedUserIDs = addedIDs

	return addedIDs, nil
}

func (r *fakeChatUserRepository) DeleteChatUser(_ context.Context, chatID, userID uuid.UUID) error {
	r.deleteCalls++
	if r.deleteUserErr != nil {
		return r.deleteUserErr
	}

	key := chatUserKey{chatID: chatID, userID: userID}
	if _, ok := r.users[key]; !ok {
		return repository.ErrNotFound
	}
	delete(r.users, key)

	return nil
}

func (r *fakeChatUserRepository) UpdateChatUserRole(_ context.Context, chatID, userID uuid.UUID, newRole model.Role) error {
	r.updateRoleCall++
	if r.updateRoleErr != nil {
		return r.updateRoleErr
	}

	key := chatUserKey{chatID: chatID, userID: userID}
	user, ok := r.users[key]
	if !ok {
		return repository.ErrNotFound
	}
	user.Role = newRole
	r.users[key] = user
	r.updatedRole = newRole

	return nil
}

func (r *fakeChatUserRepository) UserInChat(_ context.Context, chatID, userID uuid.UUID) (bool, error) {
	_, ok := r.users[chatUserKey{chatID: chatID, userID: userID}]

	return ok, nil
}

type fakeChatRepository struct {
	chats map[uuid.UUID]model.Chat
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

type fakeProfileClient struct {
	idsByLogin    map[string]uuid.UUID
	loginsByID    map[uuid.UUID]string
	nicknamesByID map[uuid.UUID]string
	err           error
}

func newFakeProfileClient(logins map[uuid.UUID]string) *fakeProfileClient {
	idsByLogin := make(map[string]uuid.UUID, len(logins))
	for id, login := range logins {
		idsByLogin[login] = id
	}

	return &fakeProfileClient{
		idsByLogin:    idsByLogin,
		loginsByID:    logins,
		nicknamesByID: make(map[uuid.UUID]string),
	}
}

func (c *fakeProfileClient) userInfo(userID uuid.UUID, login string) model.UserInfo {
	nickname := login
	if value, ok := c.nicknamesByID[userID]; ok {
		nickname = value
	}

	return model.UserInfo{ID: userID, Login: login, Nickname: nickname}
}

func (c *fakeProfileClient) GetUsersByIDs(_ context.Context, userIDs []uuid.UUID) ([]model.UserInfo, error) {
	if c.err != nil {
		return nil, c.err
	}

	result := make([]model.UserInfo, 0, len(userIDs))
	for _, userID := range userIDs {
		if login, ok := c.loginsByID[userID]; ok {
			result = append(result, c.userInfo(userID, login))
		}
	}

	return result, nil
}

func (c *fakeProfileClient) GetUsersByLogins(_ context.Context, userLogins []string) ([]model.UserInfo, error) {
	if c.err != nil {
		return nil, c.err
	}

	result := make([]model.UserInfo, 0, len(userLogins))
	for _, login := range userLogins {
		if userID, ok := c.idsByLogin[login]; ok {
			result = append(result, c.userInfo(userID, login))
		}
	}

	return result, nil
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

func TestUpdateChatUserRoleMatrix(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000001")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000002")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000003")

	tests := []struct {
		name          string
		requesterRole model.Role
		targetRole    model.Role
		newRole       model.Role
		wantErr       error
		wantUpdated   bool
	}{
		{
			name:          "common cannot grant admin",
			requesterRole: model.Common,
			targetRole:    model.Common,
			newRole:       model.Admin,
			wantErr:       errs.ErrForbidden,
		},
		{
			name:          "common cannot grant owner",
			requesterRole: model.Common,
			targetRole:    model.Common,
			newRole:       model.Owner,
			wantErr:       errs.ErrForbidden,
		},
		{
			name:          "admin can grant admin",
			requesterRole: model.Admin,
			targetRole:    model.Common,
			newRole:       model.Admin,
			wantUpdated:   true,
		},
		{
			name:          "admin cannot grant owner",
			requesterRole: model.Admin,
			targetRole:    model.Common,
			newRole:       model.Owner,
			wantErr:       errs.ErrForbidden,
		},
		{
			name:          "admin cannot change another admin",
			requesterRole: model.Admin,
			targetRole:    model.Admin,
			newRole:       model.Common,
			wantErr:       errs.ErrForbidden,
		},
		{
			name:          "owner can grant owner to common",
			requesterRole: model.Owner,
			targetRole:    model.Common,
			newRole:       model.Owner,
			wantUpdated:   true,
		},
		{
			name:          "owner can grant owner to admin",
			requesterRole: model.Owner,
			targetRole:    model.Admin,
			newRole:       model.Owner,
			wantUpdated:   true,
		},
		{
			name:          "owner can demote admin to common",
			requesterRole: model.Owner,
			targetRole:    model.Admin,
			newRole:       model.Common,
			wantUpdated:   true,
		},
		{
			name:          "owner cannot change another owner",
			requesterRole: model.Owner,
			targetRole:    model.Owner,
			newRole:       model.Common,
			wantErr:       errs.ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newFakeChatUserRepository(
				model.ChatUser{ID: requesterID, ChatID: chatID, Role: tt.requesterRole},
				model.ChatUser{ID: targetID, ChatID: chatID, Role: tt.targetRole},
			)
			service := New(repo, nil, nil, nil, nil)

			err := service.UpdateChatUserRole(context.Background(), chatID, targetID, tt.newRole, requesterID)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Zero(t, repo.updateRoleCall)
				return
			}

			require.NoError(t, err)
			require.True(t, tt.wantUpdated, "test case does not expect an update")
			require.Equal(t, 1, repo.updateRoleCall)
			require.Equal(t, tt.newRole, repo.updatedRole)
		})
	}
}

func TestUpdateChatUserRoleRejectsSelfChange(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000001")
	userID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000002")

	repo := newFakeChatUserRepository(model.ChatUser{ID: userID, ChatID: chatID, Role: model.Owner})
	service := New(repo, nil, nil, nil, nil)

	err := service.UpdateChatUserRole(context.Background(), chatID, userID, model.Common, userID)
	require.ErrorIs(t, err, errs.ErrForbidden)
	require.Zero(t, repo.updateRoleCall)
}

func TestUpdateChatUserRoleRejectsInvalidRole(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000001")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000002")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000003")

	repo := newFakeChatUserRepository(
		model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Owner},
		model.ChatUser{ID: targetID, ChatID: chatID, Role: model.Common},
	)
	service := New(repo, nil, nil, nil, nil)

	err := service.UpdateChatUserRole(context.Background(), chatID, targetID, model.Role("superadmin"), requesterID)
	require.ErrorIs(t, err, errs.ErrInvalidRequest)
	require.Zero(t, repo.updateRoleCall)
}

func TestUpdateChatUserRoleMapsMissingRequesterToNotFound(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000001")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000002")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000003")

	repo := newFakeChatUserRepository(model.ChatUser{ID: targetID, ChatID: chatID, Role: model.Common})
	service := New(repo, nil, nil, nil, nil)

	err := service.UpdateChatUserRole(context.Background(), chatID, targetID, model.Admin, requesterID)
	require.ErrorIs(t, err, errs.ErrChatNotFound)
	require.Zero(t, repo.updateRoleCall)
}

func TestUpdateChatUserRoleMapsMissingTargetToNotFound(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000001")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000002")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000003")

	repo := newFakeChatUserRepository(model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Owner})
	service := New(repo, nil, nil, nil, nil)

	err := service.UpdateChatUserRole(context.Background(), chatID, targetID, model.Admin, requesterID)
	require.ErrorIs(t, err, errs.ErrUserNotFound)
	require.Zero(t, repo.updateRoleCall)
}

func newChatUserTestService(
	chat model.Chat,
	users []model.ChatUser,
	profileClient *fakeProfileClient,
) (*Service, *fakeChatUserRepository, *fakeDispatcher) {
	repo := newFakeChatUserRepository(users...)
	dispatcher := &fakeDispatcher{}
	service := New(repo, newFakeChatRepository(chat), dispatcher, profileClient, nil)

	return service, repo, dispatcher
}

func containsID(ids []uuid.UUID, target uuid.UUID) bool {
	for _, id := range ids {
		if id == target {
			return true
		}
	}

	return false
}

func captureUserAuditLogger(t *testing.T) *bytes.Buffer {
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

func userAuditEntries(t *testing.T, buf *bytes.Buffer) []map[string]any {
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

func TestChatUserMutationsEmitAuditEvents(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000610")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000611")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000612")
	newUserID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000613")
	requestID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000614")

	buf := captureUserAuditLogger(t)

	chat := model.Chat{ID: chatID, IsGroup: true}
	users := []model.ChatUser{
		{ID: requesterID, ChatID: chatID, Role: model.Admin},
		{ID: targetID, ChatID: chatID, Role: model.Common},
	}
	sso := newFakeProfileClient(map[uuid.UUID]string{
		requesterID: "requester-login",
		targetID:    "target-login",
		newUserID:   "newbie-login",
	})
	service, _, _ := newChatUserTestService(chat, users, sso)

	ctx := logger.ContextWithRequestID(context.Background(), requestID)

	require.NoError(t, service.AddChatUsers(ctx, chatID, []string{"newbie-login"}, requesterID))
	require.NoError(t, service.UpdateChatUserRole(ctx, chatID, newUserID, model.Admin, requesterID))
	require.NoError(t, service.DeleteChatUser(ctx, chatID, targetID, requesterID))

	entries := userAuditEntries(t, buf)
	require.Len(t, entries, 3)

	require.Equal(t, "chat.user.added", entries[0]["action"])
	targetIDs, ok := entries[0]["target_ids"].([]any)
	require.True(t, ok)
	require.Len(t, targetIDs, 1)
	require.Equal(t, newUserID.String(), targetIDs[0])

	require.Equal(t, "chat.user.role_changed", entries[1]["action"])
	require.Equal(t, string(model.Common), entries[1]["old_role"])
	require.Equal(t, string(model.Admin), entries[1]["new_role"])

	require.Equal(t, "chat.user.removed", entries[2]["action"])
	require.Equal(t, targetID.String(), entries[2]["target_id"])

	for _, entry := range entries {
		require.Equal(t, requestID.String(), entry["request_id"])
		require.Equal(t, "success", entry["result"])
	}

	output := buf.String()
	for _, pii := range []string{"requester-login", "target-login", "newbie-login"} {
		require.NotContains(t, output, pii)
	}
}

func TestDeniedRoleChangeDoesNotEmitAudit(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000615")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000616")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000617")

	buf := captureUserAuditLogger(t)

	chat := model.Chat{ID: chatID, IsGroup: true}
	users := []model.ChatUser{
		{ID: requesterID, ChatID: chatID, Role: model.Admin},
		{ID: targetID, ChatID: chatID, Role: model.Common},
	}
	service, _, _ := newChatUserTestService(chat, users, newFakeProfileClient(nil))

	err := service.UpdateChatUserRole(context.Background(), chatID, targetID, model.Owner, requesterID)
	require.ErrorIs(t, err, errs.ErrForbidden)
	require.Empty(t, userAuditEntries(t, buf))
}

func TestChatUserAuditIsWrittenBeforeDispatcherPanic(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000618")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000619")
	newUserID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000620")

	buf := captureUserAuditLogger(t)

	chat := model.Chat{ID: chatID, IsGroup: true}
	users := []model.ChatUser{{ID: requesterID, ChatID: chatID, Role: model.Admin}}
	sso := newFakeProfileClient(map[uuid.UUID]string{
		requesterID: "requester-login",
		newUserID:   "newbie-login",
	})
	repo := newFakeChatUserRepository(users...)
	dispatcher := &fakeDispatcher{panicOnPublish: true}
	service := New(repo, newFakeChatRepository(chat), dispatcher, sso, nil)

	require.Panics(t, func() {
		_ = service.AddChatUsers(context.Background(), chatID, []string{"newbie-login"}, requesterID)
	})

	entries := userAuditEntries(t, buf)
	require.Len(t, entries, 1)
	require.Equal(t, "chat.user.added", entries[0]["action"])
}

func TestGetChatUsersAccess(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000130")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000131")
	otherID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000132")

	t.Run("missing chat", func(t *testing.T) {
		service := New(newFakeChatUserRepository(), newFakeChatRepository(), &fakeDispatcher{}, newFakeProfileClient(nil), nil)

		_, err := service.GetChatUsers(context.Background(), chatID, requesterID)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
	})

	t.Run("non-member", func(t *testing.T) {
		chat := model.Chat{ID: chatID, IsGroup: true}
		users := []model.ChatUser{{ID: otherID, ChatID: chatID, Role: model.Common}}
		service, _, _ := newChatUserTestService(chat, users, newFakeProfileClient(nil))

		_, err := service.GetChatUsers(context.Background(), chatID, requesterID)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
	})

	t.Run("member", func(t *testing.T) {
		chat := model.Chat{ID: chatID, IsGroup: true}
		users := []model.ChatUser{
			{ID: requesterID, ChatID: chatID, Role: model.Common},
			{ID: otherID, ChatID: chatID, Role: model.Admin},
		}
		service, _, _ := newChatUserTestService(chat, users, newFakeProfileClient(nil))

		result, err := service.GetChatUsers(context.Background(), chatID, requesterID)
		require.NoError(t, err)
		require.Len(t, result, 2)
	})
}

func TestAddChatUsersPermissionMatrix(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000010")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000011")
	existingID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000012")
	newUserID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000013")

	tests := []struct {
		name          string
		requesterRole model.Role
		wantErr       error
		wantAdded     bool
	}{
		{name: "common cannot add users", requesterRole: model.Common, wantErr: errs.ErrForbidden},
		{name: "admin can add users", requesterRole: model.Admin, wantAdded: true},
		{name: "owner can add users", requesterRole: model.Owner, wantAdded: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chat := model.Chat{ID: chatID, IsGroup: true}
			users := []model.ChatUser{
				{ID: requesterID, ChatID: chatID, Role: tt.requesterRole},
				{ID: existingID, ChatID: chatID, Role: model.Common},
			}
			sso := newFakeProfileClient(map[uuid.UUID]string{
				requesterID: "requester",
				newUserID:   "newbie",
			})
			service, repo, dispatcher := newChatUserTestService(chat, users, sso)

			err := service.AddChatUsers(context.Background(), chatID, []string{"newbie"}, requesterID)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Zero(t, repo.addUsersCalls)
				require.Empty(t, dispatcher.events)
				return
			}

			require.NoError(t, err)
			require.True(t, tt.wantAdded, "test case does not expect users to be added")
			require.Equal(t, 1, repo.addUsersCalls)
			require.Equal(t, []uuid.UUID{newUserID}, repo.addedUserIDs)
			require.Len(t, dispatcher.events, 1)
			require.Equal(t, event.CreateChatUser, dispatcher.events[0].event.Type)
			require.True(t, containsID(dispatcher.events[0].userIDs, requesterID))
			require.True(t, containsID(dispatcher.events[0].userIDs, existingID))
			require.True(t, containsID(dispatcher.events[0].userIDs, newUserID))
		})
	}
}

func TestAddChatUsersRejectsPersonalChat(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000020")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000021")
	newUserID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000022")

	tests := []struct {
		name          string
		requesterRole model.Role
		wantErr       error
	}{
		{name: "admin cannot add to personal chat", requesterRole: model.Admin, wantErr: errs.ErrInvalidRequest},
		{name: "owner cannot add to personal chat", requesterRole: model.Owner, wantErr: errs.ErrInvalidRequest},
		{name: "common cannot add to personal chat", requesterRole: model.Common, wantErr: errs.ErrForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chat := model.Chat{ID: chatID, IsGroup: false}
			users := []model.ChatUser{{ID: requesterID, ChatID: chatID, Role: tt.requesterRole}}
			sso := newFakeProfileClient(map[uuid.UUID]string{newUserID: "newbie"})
			service, repo, _ := newChatUserTestService(chat, users, sso)

			err := service.AddChatUsers(context.Background(), chatID, []string{"newbie"}, requesterID)
			require.ErrorIs(t, err, tt.wantErr)
			require.Zero(t, repo.addUsersCalls)
		})
	}
}

func TestAddChatUsersHidesMissingChatAndNonMember(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000030")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000031")

	t.Run("missing chat", func(t *testing.T) {
		service := New(newFakeChatUserRepository(), newFakeChatRepository(), &fakeDispatcher{}, newFakeProfileClient(nil), nil)

		err := service.AddChatUsers(context.Background(), chatID, []string{"newbie"}, requesterID)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
	})

	t.Run("non-member", func(t *testing.T) {
		chat := model.Chat{ID: chatID, IsGroup: true}
		service, repo, _ := newChatUserTestService(chat, nil, newFakeProfileClient(nil))

		err := service.AddChatUsers(context.Background(), chatID, []string{"newbie"}, requesterID)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
		require.Zero(t, repo.addUsersCalls)
	})
}

func TestAddChatUsersUnknownLoginIsAtomic(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000040")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000041")
	knownUserID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000042")

	chat := model.Chat{ID: chatID, IsGroup: true}
	users := []model.ChatUser{{ID: requesterID, ChatID: chatID, Role: model.Admin}}
	sso := newFakeProfileClient(map[uuid.UUID]string{
		requesterID: "requester",
		knownUserID: "known",
	})
	service, repo, dispatcher := newChatUserTestService(chat, users, sso)

	err := service.AddChatUsers(context.Background(), chatID, []string{"known", "missing"}, requesterID)
	require.ErrorIs(t, err, errs.ErrUserNotFound)
	require.Zero(t, repo.addUsersCalls)
	require.Empty(t, dispatcher.events)

	_, err = repo.GetChatUser(context.Background(), chatID, knownUserID)
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestAddChatUsersDeduplicatesAndIgnoresSelf(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000050")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000051")
	newUserID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000052")

	chat := model.Chat{ID: chatID, IsGroup: true}
	users := []model.ChatUser{{ID: requesterID, ChatID: chatID, Role: model.Admin}}
	sso := newFakeProfileClient(map[uuid.UUID]string{
		requesterID: "admin",
		newUserID:   "newbie",
	})
	service, repo, dispatcher := newChatUserTestService(chat, users, sso)

	err := service.AddChatUsers(context.Background(), chatID, []string{"newbie", "newbie", "admin"}, requesterID)
	require.NoError(t, err)
	require.Equal(t, 1, repo.addUsersCalls)
	require.Equal(t, []uuid.UUID{newUserID}, repo.addedUserIDs)
	require.Len(t, dispatcher.events, 1)
	require.True(t, containsID(dispatcher.events[0].userIDs, requesterID))
	require.True(t, containsID(dispatcher.events[0].userIDs, newUserID))
}

func TestAddChatUsersNoOpWhenAlreadyMember(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000060")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000061")
	memberID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000062")

	chat := model.Chat{ID: chatID, IsGroup: true}
	users := []model.ChatUser{
		{ID: requesterID, ChatID: chatID, Role: model.Admin},
		{ID: memberID, ChatID: chatID, Role: model.Common},
	}
	sso := newFakeProfileClient(map[uuid.UUID]string{
		requesterID: "admin",
		memberID:    "member",
	})
	service, repo, dispatcher := newChatUserTestService(chat, users, sso)

	err := service.AddChatUsers(context.Background(), chatID, []string{"member"}, requesterID)
	require.NoError(t, err)
	require.Zero(t, repo.addUsersCalls)
	require.Empty(t, dispatcher.events)
}

func TestAddChatUsersLimits(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000070")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000071")

	t.Run("per request limit", func(t *testing.T) {
		names := make([]string, 0, maxUsersPerAdd+1)
		logins := map[uuid.UUID]string{requesterID: "admin"}
		for i := 0; i <= maxUsersPerAdd; i++ {
			userID := uuid.New()
			name := "user" + userID.String()
			names = append(names, name)
			logins[userID] = name
		}
		sso := newFakeProfileClient(logins)

		chat := model.Chat{ID: chatID, IsGroup: true}
		users := []model.ChatUser{{ID: requesterID, ChatID: chatID, Role: model.Admin}}
		service, repo, _ := newChatUserTestService(chat, users, sso)

		err := service.AddChatUsers(context.Background(), chatID, names, requesterID)
		require.ErrorIs(t, err, errs.ErrInvalidRequest)
		require.Zero(t, repo.addUsersCalls)
	})

	t.Run("chat member limit", func(t *testing.T) {
		users := make([]model.ChatUser, 0, maxChatUsers)
		logins := map[uuid.UUID]string{requesterID: "admin"}
		users = append(users, model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Admin})
		for i := 0; i < maxChatUsers-2; i++ {
			userID := uuid.New()
			users = append(users, model.ChatUser{ID: userID, ChatID: chatID, Role: model.Common})
			logins[userID] = "member" + userID.String()
		}

		firstNewID := uuid.New()
		secondNewID := uuid.New()
		logins[firstNewID] = "new1"
		logins[secondNewID] = "new2"

		chat := model.Chat{ID: chatID, IsGroup: true}
		service, repo, _ := newChatUserTestService(chat, users, newFakeProfileClient(logins))

		err := service.AddChatUsers(context.Background(), chatID, []string{"new1", "new2"}, requesterID)
		require.ErrorIs(t, err, errs.ErrConflict)
		require.Zero(t, repo.addUsersCalls)
	})
}

func TestDeleteChatUserSelfRemoval(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000090")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000091")
	otherOwnerID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000092")

	tests := []struct {
		name           string
		isGroup        bool
		requesterRole  model.Role
		withOtherOwner bool
		wantErr        error
		wantDeleted    bool
	}{
		{
			name:          "last owner cannot leave group",
			isGroup:       true,
			requesterRole: model.Owner,
			wantErr:       errs.ErrConflict,
		},
		{
			name:           "owner can leave group with another owner",
			isGroup:        true,
			requesterRole:  model.Owner,
			withOtherOwner: true,
			wantDeleted:    true,
		},
		{
			name:          "admin can leave group",
			isGroup:       true,
			requesterRole: model.Admin,
			wantDeleted:   true,
		},
		{
			name:          "common can leave group",
			isGroup:       true,
			requesterRole: model.Common,
			wantDeleted:   true,
		},
		{
			name:           "owner cannot leave personal chat",
			isGroup:        false,
			requesterRole:  model.Owner,
			withOtherOwner: true,
			wantErr:        errs.ErrConflict,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chat := model.Chat{ID: chatID, IsGroup: tt.isGroup}
			users := []model.ChatUser{{ID: requesterID, ChatID: chatID, Role: tt.requesterRole}}
			logins := map[uuid.UUID]string{requesterID: "requester"}
			if tt.withOtherOwner {
				users = append(users, model.ChatUser{ID: otherOwnerID, ChatID: chatID, Role: model.Owner})
				logins[otherOwnerID] = "other-owner"
			}
			service, repo, dispatcher := newChatUserTestService(chat, users, newFakeProfileClient(logins))

			err := service.DeleteChatUser(context.Background(), chatID, requesterID, requesterID)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Zero(t, repo.deleteCalls)
				require.Empty(t, dispatcher.events)
				return
			}

			require.NoError(t, err)
			require.True(t, tt.wantDeleted, "test case does not expect deletion")
			require.Equal(t, 1, repo.deleteCalls)
			require.Len(t, dispatcher.events, 1)

			published := dispatcher.events[0]
			require.Equal(t, event.DeleteChatUser, published.event.Type)
			require.True(t, containsID(published.userIDs, requesterID))

			payload, ok := published.event.Payload.(event.DeleteChatUserEvent)
			require.True(t, ok)
			require.Equal(t, requesterID, payload.DeletedUserID)
		})
	}
}

func TestDeleteChatUserByRequester(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000100")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000101")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000102")

	tests := []struct {
		name          string
		requesterRole model.Role
		targetRole    model.Role
		wantErr       error
		wantDeleted   bool
	}{
		{name: "admin removes common", requesterRole: model.Admin, targetRole: model.Common, wantDeleted: true},
		{name: "owner removes admin", requesterRole: model.Owner, targetRole: model.Admin, wantDeleted: true},
		{name: "owner removes common", requesterRole: model.Owner, targetRole: model.Common, wantDeleted: true},
		{name: "admin cannot remove admin", requesterRole: model.Admin, targetRole: model.Admin, wantErr: errs.ErrForbidden},
		{name: "common cannot remove common", requesterRole: model.Common, targetRole: model.Common, wantErr: errs.ErrForbidden},
		{name: "admin cannot remove owner", requesterRole: model.Admin, targetRole: model.Owner, wantErr: errs.ErrForbidden},
		{name: "owner cannot remove owner", requesterRole: model.Owner, targetRole: model.Owner, wantErr: errs.ErrForbidden},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			chat := model.Chat{ID: chatID, IsGroup: true}
			users := []model.ChatUser{
				{ID: requesterID, ChatID: chatID, Role: tt.requesterRole},
				{ID: targetID, ChatID: chatID, Role: tt.targetRole},
			}
			logins := map[uuid.UUID]string{
				requesterID: "requester",
				targetID:    "target",
			}
			service, repo, dispatcher := newChatUserTestService(chat, users, newFakeProfileClient(logins))

			err := service.DeleteChatUser(context.Background(), chatID, targetID, requesterID)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Zero(t, repo.deleteCalls)
				require.Empty(t, dispatcher.events)
				return
			}

			require.NoError(t, err)
			require.True(t, tt.wantDeleted, "test case does not expect deletion")
			require.Equal(t, 1, repo.deleteCalls)
			require.Len(t, dispatcher.events, 1)

			published := dispatcher.events[0]
			require.True(t, containsID(published.userIDs, targetID))

			payload, ok := published.event.Payload.(event.DeleteChatUserEvent)
			require.True(t, ok)
			require.Equal(t, targetID, payload.DeletedUserID)
		})
	}
}

func TestDeleteChatUserEventUsesNicknames(t *testing.T) {
	chatID := uuid.NewV7()
	requesterID := uuid.NewV7()
	targetID := uuid.NewV7()

	chat := model.Chat{ID: chatID, IsGroup: true}
	users := []model.ChatUser{
		{ID: requesterID, ChatID: chatID, Role: model.Owner},
		{ID: targetID, ChatID: chatID, Role: model.Common},
	}
	profileClient := newFakeProfileClient(map[uuid.UUID]string{
		requesterID: "owner_login",
		targetID:    "target_login",
	})
	profileClient.nicknamesByID[requesterID] = "Owner Nick"
	profileClient.nicknamesByID[targetID] = "Target Nick"

	service, _, dispatcher := newChatUserTestService(chat, users, profileClient)

	err := service.DeleteChatUser(context.Background(), chatID, targetID, requesterID)
	require.NoError(t, err)
	require.Len(t, dispatcher.events, 1)

	payload, ok := dispatcher.events[0].event.Payload.(event.DeleteChatUserEvent)
	require.True(t, ok)
	require.Equal(t, "Owner Nick", payload.UserName)
	require.Equal(t, "Target Nick", payload.DeletedUserName)
}

func TestDeleteChatUserMissingChatOrRequester(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000110")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000111")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000112")

	t.Run("missing chat", func(t *testing.T) {
		service := New(newFakeChatUserRepository(), newFakeChatRepository(), &fakeDispatcher{}, newFakeProfileClient(nil), nil)

		err := service.DeleteChatUser(context.Background(), chatID, requesterID, requesterID)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
	})

	t.Run("self-removal of absent user", func(t *testing.T) {
		chat := model.Chat{ID: chatID, IsGroup: true}
		service, repo, _ := newChatUserTestService(chat, nil, newFakeProfileClient(nil))

		err := service.DeleteChatUser(context.Background(), chatID, requesterID, requesterID)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
		require.Zero(t, repo.deleteCalls)
	})

	t.Run("non-member requester", func(t *testing.T) {
		chat := model.Chat{ID: chatID, IsGroup: true}
		users := []model.ChatUser{{ID: targetID, ChatID: chatID, Role: model.Common}}
		service, repo, _ := newChatUserTestService(chat, users, newFakeProfileClient(nil))

		err := service.DeleteChatUser(context.Background(), chatID, targetID, requesterID)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
		require.Zero(t, repo.deleteCalls)
	})

	t.Run("absent target", func(t *testing.T) {
		chat := model.Chat{ID: chatID, IsGroup: true}
		users := []model.ChatUser{{ID: requesterID, ChatID: chatID, Role: model.Admin}}
		service, repo, _ := newChatUserTestService(chat, users, newFakeProfileClient(nil))

		err := service.DeleteChatUser(context.Background(), chatID, targetID, requesterID)
		require.ErrorIs(t, err, errs.ErrUserNotFound)
		require.Zero(t, repo.deleteCalls)
	})
}

func TestDeleteChatUserMapsRepositoryLastOwnerGuard(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000120")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000121")
	otherOwnerID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000122")

	chat := model.Chat{ID: chatID, IsGroup: true}
	users := []model.ChatUser{
		{ID: requesterID, ChatID: chatID, Role: model.Owner},
		{ID: otherOwnerID, ChatID: chatID, Role: model.Owner},
	}
	logins := map[uuid.UUID]string{
		requesterID:  "requester",
		otherOwnerID: "other-owner",
	}
	service, repo, dispatcher := newChatUserTestService(chat, users, newFakeProfileClient(logins))
	repo.deleteUserErr = repository.ErrLastOwner

	err := service.DeleteChatUser(context.Background(), chatID, requesterID, requesterID)
	require.ErrorIs(t, err, errs.ErrConflict)
	require.Empty(t, dispatcher.events)
}

func TestAddChatUsersPublishesOneEventPerAddedUser(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000080")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000081")
	existingID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000082")
	firstNewID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000083")
	secondNewID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000084")

	chat := model.Chat{ID: chatID, IsGroup: true}
	users := []model.ChatUser{
		{ID: requesterID, ChatID: chatID, Role: model.Admin},
		{ID: existingID, ChatID: chatID, Role: model.Common},
	}
	sso := newFakeProfileClient(map[uuid.UUID]string{
		requesterID: "admin",
		existingID:  "existing",
		firstNewID:  "new1",
		secondNewID: "new2",
	})
	service, repo, dispatcher := newChatUserTestService(chat, users, sso)

	err := service.AddChatUsers(context.Background(), chatID, []string{"new1", "new2"}, requesterID)
	require.NoError(t, err)
	require.Len(t, repo.addedUserIDs, 2)
	require.Len(t, dispatcher.events, 2)

	for _, published := range dispatcher.events {
		require.Equal(t, event.CreateChatUser, published.event.Type)
		for _, userID := range []uuid.UUID{requesterID, existingID, firstNewID, secondNewID} {
			require.True(t, containsID(published.userIDs, userID))
		}
	}
}
