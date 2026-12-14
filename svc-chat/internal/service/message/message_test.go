package message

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

type fakeMessageRepository struct {
	messages map[uuid.UUID]model.Message
	page     []model.Message

	getMessagesCalls int
	createCalls      int
	updateCalls      int
	deleteCalls      int

	createErr error
	updateErr error
	deleteErr error
}

func newFakeMessageRepository(messages ...model.Message) *fakeMessageRepository {
	repo := &fakeMessageRepository{
		messages: make(map[uuid.UUID]model.Message, len(messages)),
	}
	for _, message := range messages {
		repo.messages[message.ID] = message
	}

	return repo
}

func (r *fakeMessageRepository) GetMessage(_ context.Context, msgID uuid.UUID) (model.Message, error) {
	message, ok := r.messages[msgID]
	if !ok {
		return model.Message{}, repository.ErrNotFound
	}

	return message, nil
}

func (r *fakeMessageRepository) GetChatMessages(context.Context, uuid.UUID, uuid.UUID, int64) ([]model.Message, error) {
	r.getMessagesCalls++

	return r.page, nil
}

func (r *fakeMessageRepository) GetAttachments(
	_ context.Context,
	messageIDs []uuid.UUID,
) (map[uuid.UUID][]model.Attachment, error) {
	result := make(map[uuid.UUID][]model.Attachment, len(messageIDs))
	for _, messageID := range messageIDs {
		if message, ok := r.messages[messageID]; ok && len(message.Attachments) > 0 {
			result[messageID] = message.Attachments
		}
	}

	return result, nil
}

func (r *fakeMessageRepository) CreateMessage(_ context.Context, msg *model.Message) error {
	r.createCalls++
	if r.createErr != nil {
		return r.createErr
	}
	r.messages[msg.ID] = *msg

	return nil
}

func (r *fakeMessageRepository) UpdateMessage(_ context.Context, msg *model.Message) error {
	r.updateCalls++
	if r.updateErr != nil {
		return r.updateErr
	}
	r.messages[msg.ID] = *msg

	return nil
}

func (r *fakeMessageRepository) DeleteMessage(_ context.Context, msgID uuid.UUID) error {
	r.deleteCalls++
	if r.deleteErr != nil {
		return r.deleteErr
	}
	delete(r.messages, msgID)

	return nil
}

type fakeChatService struct {
	exists bool
	err    error
}

func (s *fakeChatService) ChatExists(context.Context, uuid.UUID) (bool, error) {
	return s.exists, s.err
}

type fakeChatUserService struct {
	users  map[uuid.UUID]map[uuid.UUID]model.ChatUser
	logins map[uuid.UUID]string
}

func newFakeChatUserService() *fakeChatUserService {
	return &fakeChatUserService{
		users:  make(map[uuid.UUID]map[uuid.UUID]model.ChatUser),
		logins: make(map[uuid.UUID]string),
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

func (s *fakeChatUserService) GetUserInfos(context.Context, []uuid.UUID) (map[uuid.UUID]model.UserInfo, error) {
	result := make(map[uuid.UUID]model.UserInfo, len(s.logins))
	for id, login := range s.logins {
		result[id] = model.UserInfo{ID: id, Login: login, Nickname: login}
	}
	return result, nil
}

type fakeMediaClient struct {
	assets       []model.MediaAsset
	attachCalled bool
	linkCalled   bool
	detachCalled bool
	detachedID   uuid.UUID
}

func (m *fakeMediaClient) Attach(
	_ context.Context,
	mediaIDs []uuid.UUID,
	_ uuid.UUID,
	_ uuid.UUID,
) ([]model.MediaAsset, error) {
	m.attachCalled = true
	return m.assetsFor(mediaIDs), nil
}

func (m *fakeMediaClient) Link(
	_ context.Context,
	mediaIDs []uuid.UUID,
	_ uuid.UUID,
) ([]model.MediaAsset, error) {
	m.linkCalled = true
	return m.assetsFor(mediaIDs), nil
}

func (m *fakeMediaClient) Detach(_ context.Context, messageID uuid.UUID) error {
	m.detachCalled = true
	m.detachedID = messageID
	return nil
}

func (m *fakeMediaClient) GetMany(_ context.Context, mediaIDs []uuid.UUID) ([]model.MediaAsset, error) {
	return m.assetsFor(mediaIDs), nil
}

func (m *fakeMediaClient) assetsFor(mediaIDs []uuid.UUID) []model.MediaAsset {
	result := make([]model.MediaAsset, 0, len(mediaIDs))
	for _, mediaID := range mediaIDs {
		for _, asset := range m.assets {
			if asset.ID == mediaID {
				result = append(result, asset)
				break
			}
		}
	}
	return result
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

func captureMessageAuditLogger(t *testing.T) *bytes.Buffer {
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

func messageAuditEntries(t *testing.T, buf *bytes.Buffer) []map[string]any {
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

func TestCreateMessageWithAttachments(t *testing.T) {
	chatID := uuid.New()
	userID := uuid.New()
	mediaID := uuid.New()

	repo := newFakeMessageRepository()
	chatUsers := newFakeChatUserService()
	chatUsers.addChatUser(model.ChatUser{ID: userID, ChatID: chatID, Role: model.Common})
	media := &fakeMediaClient{assets: []model.MediaAsset{{
		ID: mediaID, Width: 800, Height: 600, ContentType: "image/jpeg", Size: 1234,
	}}}
	service := New(repo, &fakeChatService{exists: true}, chatUsers, &fakeDispatcher{}, 4096, media)

	message, err := service.CreateMessage(
		context.Background(),
		userID,
		chatID,
		"",
		nil,
		[]uuid.UUID{mediaID},
	)
	require.NoError(t, err)
	require.True(t, media.attachCalled)
	require.Len(t, message.Attachments, 1)
	require.Equal(t, mediaID, message.Attachments[0].ID)
	require.Equal(t, 800, message.Attachments[0].Width)
	require.Len(t, repo.messages[message.ID].Attachments, 1)
}

func TestCreateMessageRejectsEmptyAndTooManyAttachments(t *testing.T) {
	chatID := uuid.New()
	userID := uuid.New()
	chatUsers := newFakeChatUserService()
	chatUsers.addChatUser(model.ChatUser{ID: userID, ChatID: chatID, Role: model.Common})
	service := New(newFakeMessageRepository(), &fakeChatService{exists: true}, chatUsers, &fakeDispatcher{}, 4096)

	_, err := service.CreateMessage(context.Background(), userID, chatID, "", nil)
	require.ErrorIs(t, err, errs.ErrInvalidRequest)

	ids := make([]uuid.UUID, 6)
	for i := range ids {
		ids[i] = uuid.New()
	}
	_, err = service.CreateMessage(context.Background(), userID, chatID, "", nil, ids)
	require.ErrorIs(t, err, errs.ErrInvalidRequest)
}

func TestGetChatMessagesHydratesAttachments(t *testing.T) {
	chatID := uuid.New()
	userID := uuid.New()
	messageID := uuid.New()
	mediaID := uuid.New()

	repo := newFakeMessageRepository(model.Message{
		ID:     messageID,
		UserID: userID,
		ChatID: chatID,
		Attachments: []model.Attachment{{
			ID: mediaID,
		}},
	})
	repo.page = []model.Message{repo.messages[messageID]}
	chatUsers := newFakeChatUserService()
	chatUsers.addChatUser(model.ChatUser{ID: userID, ChatID: chatID, Role: model.Common})
	media := &fakeMediaClient{assets: []model.MediaAsset{{
		ID: mediaID, Width: 640, Height: 480, ContentType: "image/png", Size: 99,
	}}}
	service := New(repo, &fakeChatService{exists: true}, chatUsers, &fakeDispatcher{}, 4096, media)

	messages, err := service.GetChatMessages(context.Background(), chatID, uuid.Nil(), 20, userID)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.Len(t, messages[0].Attachments, 1)
	require.Equal(t, 640, messages[0].Attachments[0].Width)
}

func TestDeleteMessageDetachesAttachments(t *testing.T) {
	chatID := uuid.New()
	userID := uuid.New()
	messageID := uuid.New()
	mediaID := uuid.New()

	repo := newFakeMessageRepository(model.Message{
		ID:     messageID,
		UserID: userID,
		ChatID: chatID,
		Attachments: []model.Attachment{{
			ID: mediaID,
		}},
	})
	media := &fakeMediaClient{}
	service := New(repo, &fakeChatService{exists: true}, newFakeChatUserService(), &fakeDispatcher{}, 4096, media)

	require.NoError(t, service.DeleteMessage(context.Background(), messageID, userID))
	require.True(t, media.detachCalled)
	require.Equal(t, messageID, media.detachedID)
}

func TestForwardMessageLinksAttachments(t *testing.T) {
	sourceChatID := uuid.New()
	targetChatID := uuid.New()
	requesterID := uuid.New()
	sourceMessageID := uuid.New()
	mediaID := uuid.New()

	source := model.Message{
		ID:     sourceMessageID,
		UserID: uuid.New(),
		ChatID: sourceChatID,
		Text:   "photo",
		Attachments: []model.Attachment{{
			ID: mediaID,
		}},
	}
	repo := newFakeMessageRepository(source)
	chatUsers := newFakeChatUserService()
	chatUsers.addChatUser(model.ChatUser{ID: requesterID, ChatID: sourceChatID, Role: model.Common})
	chatUsers.addChatUser(model.ChatUser{ID: requesterID, ChatID: targetChatID, Role: model.Common})
	media := &fakeMediaClient{assets: []model.MediaAsset{{
		ID: mediaID, Width: 800, Height: 600, ContentType: "image/jpeg", Size: 10,
	}}}
	service := New(repo, &fakeChatService{exists: true}, chatUsers, &fakeDispatcher{}, 4096, media)

	forwarded, err := service.ForwardMessage(context.Background(), requesterID, targetChatID, sourceMessageID)
	require.NoError(t, err)
	require.True(t, media.linkCalled)
	require.Len(t, forwarded.Attachments, 1)
	require.Equal(t, mediaID, forwarded.Attachments[0].ID)
}

func TestMessageModerationDeletionEmitsAuditEvent(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000620")
	msgID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000621")
	authorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000622")
	moderatorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000623")
	requestID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000624")

	t.Run("moderator deletion", func(t *testing.T) {
		buf := captureMessageAuditLogger(t)
		repo := newFakeMessageRepository(model.Message{
			ID:     msgID,
			UserID: authorID,
			ChatID: chatID,
			Text:   "hello private text",
		})
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: authorID, ChatID: chatID, Role: model.Common})
		chatUserService.addChatUser(model.ChatUser{ID: moderatorID, ChatID: chatID, Role: model.Admin})
		service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

		ctx := logger.ContextWithRequestID(context.Background(), requestID)
		require.NoError(t, service.DeleteMessage(ctx, msgID, moderatorID))

		entries := messageAuditEntries(t, buf)
		require.Len(t, entries, 1)

		entry := entries[0]
		require.Equal(t, "chat.message.deleted", entry["action"])
		require.Equal(t, moderatorID.String(), entry["actor_id"])
		require.Equal(t, msgID.String(), entry["message_id"])
		require.Equal(t, requestID.String(), entry["request_id"])
		require.NotContains(t, buf.String(), "hello private text")
	})

	t.Run("author deletion is not audited", func(t *testing.T) {
		buf := captureMessageAuditLogger(t)
		repo := newFakeMessageRepository(model.Message{
			ID:     msgID,
			UserID: authorID,
			ChatID: chatID,
			Text:   "hello private text",
		})
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: authorID, ChatID: chatID, Role: model.Common})
		service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

		require.NoError(t, service.DeleteMessage(context.Background(), msgID, authorID))
		require.Empty(t, messageAuditEntries(t, buf))
	})
}

func TestMessageAuditIsWrittenBeforeDispatcherPanic(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000625")
	msgID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000626")
	authorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000627")
	moderatorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000628")

	buf := captureMessageAuditLogger(t)

	repo := newFakeMessageRepository(model.Message{
		ID:     msgID,
		UserID: authorID,
		ChatID: chatID,
		Text:   "private message",
	})
	chatUserService := newFakeChatUserService()
	chatUserService.addChatUser(model.ChatUser{ID: authorID, ChatID: chatID, Role: model.Common})
	chatUserService.addChatUser(model.ChatUser{ID: moderatorID, ChatID: chatID, Role: model.Admin})
	dispatcher := &fakeDispatcher{panicOnPublish: true}
	service := New(repo, &fakeChatService{exists: true}, chatUserService, dispatcher, 4096)

	require.Panics(t, func() {
		_ = service.DeleteMessage(context.Background(), msgID, moderatorID)
	})

	entries := messageAuditEntries(t, buf)
	require.Len(t, entries, 1)
	require.Equal(t, "chat.message.deleted", entries[0]["action"])
}

func TestGetChatMessagesAccess(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000300")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000301")
	authorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000302")

	t.Run("missing chat", func(t *testing.T) {
		repo := newFakeMessageRepository()
		chatUserService := newFakeChatUserService()
		service := New(repo, &fakeChatService{exists: false}, chatUserService, &fakeDispatcher{}, 4096)

		_, err := service.GetChatMessages(context.Background(), chatID, uuid.Nil(), 20, requesterID)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
		require.Zero(t, repo.getMessagesCalls)
	})

	t.Run("non-member", func(t *testing.T) {
		repo := newFakeMessageRepository()
		chatUserService := newFakeChatUserService()
		service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

		_, err := service.GetChatMessages(context.Background(), chatID, uuid.Nil(), 20, requesterID)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
		require.Zero(t, repo.getMessagesCalls)
	})

	t.Run("member", func(t *testing.T) {
		repo := newFakeMessageRepository()
		repo.page = []model.Message{
			{ID: uuid.New(), UserID: authorID, ChatID: chatID, Text: "hello"},
		}
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Common})
		chatUserService.logins[authorID] = "author"
		service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

		messages, err := service.GetChatMessages(context.Background(), chatID, uuid.Nil(), 20, requesterID)
		require.NoError(t, err)
		require.Len(t, messages, 1)
		require.Equal(t, "author", messages[0].UserName)
	})
}

func TestGetChatMessagesFillsReplyAuthorName(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000330")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000331")
	authorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000332")
	replyAuthorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000333")
	replyMsgID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000334")

	repo := newFakeMessageRepository()
	repo.page = []model.Message{
		{
			ID:      uuid.New(),
			UserID:  authorID,
			ChatID:  chatID,
			Text:    "reply",
			ReplyTo: &model.MessagePreview{ID: replyMsgID, UserID: replyAuthorID, Text: "original"},
		},
	}
	chatUserService := newFakeChatUserService()
	chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Common})
	chatUserService.logins[authorID] = "author"
	chatUserService.logins[replyAuthorID] = "reply-author"
	service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

	messages, err := service.GetChatMessages(context.Background(), chatID, uuid.Nil(), 20, requesterID)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.NotNil(t, messages[0].ReplyTo)
	require.Equal(t, "reply-author", messages[0].ReplyTo.UserName)
}

func TestGetChatMessagesFillsForwardedFromName(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000335")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000336")
	authorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000337")
	originalAuthorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000338")

	repo := newFakeMessageRepository()
	repo.page = []model.Message{
		{
			ID:            uuid.New(),
			UserID:        authorID,
			ChatID:        chatID,
			Text:          "forwarded",
			ForwardedFrom: &model.ForwardedFrom{UserID: originalAuthorID},
		},
	}
	chatUserService := newFakeChatUserService()
	chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Common})
	chatUserService.logins[authorID] = "author"
	chatUserService.logins[originalAuthorID] = "original-author"
	service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

	messages, err := service.GetChatMessages(context.Background(), chatID, uuid.Nil(), 20, requesterID)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	require.NotNil(t, messages[0].ForwardedFrom)
	require.Equal(t, "original-author", messages[0].ForwardedFrom.UserName)
}

func TestCreateMessagePropagatesChatExistenceError(t *testing.T) {
	chatID := uuid.New()
	requesterID := uuid.New()
	service := New(
		newFakeMessageRepository(),
		&fakeChatService{err: repository.ErrDatabase},
		newFakeChatUserService(),
		&fakeDispatcher{},
		4096,
	)

	_, err := service.CreateMessage(context.Background(), requesterID, chatID, "hello", nil)
	require.ErrorIs(t, err, errs.ErrDatabase)
	require.NotErrorIs(t, err, errs.ErrChatNotFound)
}

func TestCreateMessageAccess(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000310")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000311")

	t.Run("missing chat", func(t *testing.T) {
		repo := newFakeMessageRepository()
		service := New(repo, &fakeChatService{exists: false}, newFakeChatUserService(), &fakeDispatcher{}, 4096)

		_, err := service.CreateMessage(context.Background(), requesterID, chatID, "hello", nil)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
		require.Zero(t, repo.createCalls)
	})

	t.Run("non-member", func(t *testing.T) {
		repo := newFakeMessageRepository()
		service := New(repo, &fakeChatService{exists: true}, newFakeChatUserService(), &fakeDispatcher{}, 4096)

		_, err := service.CreateMessage(context.Background(), requesterID, chatID, "hello", nil)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
		require.Zero(t, repo.createCalls)
	})

	t.Run("member", func(t *testing.T) {
		repo := newFakeMessageRepository()
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Common})
		chatUserService.logins[requesterID] = "requester"
		dispatcher := &fakeDispatcher{}
		service := New(repo, &fakeChatService{exists: true}, chatUserService, dispatcher, 4096)

		message, err := service.CreateMessage(context.Background(), requesterID, chatID, "hello", nil)
		require.NoError(t, err)
		require.NotNil(t, message)
		require.Equal(t, 1, repo.createCalls)
		require.Len(t, dispatcher.events, 1)
		require.Equal(t, event.CreateMsg, dispatcher.events[0].event.Type)

		payload, ok := dispatcher.events[0].event.Payload.(event.CreateMsgEvent)
		require.True(t, ok)
		require.Equal(t, message.ID, payload.MsgID)
	})
}

func TestCreateMessageWithReply(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000340")
	otherChatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000341")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000342")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000343")
	targetAuthorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000344")

	t.Run("same chat", func(t *testing.T) {
		repo := newFakeMessageRepository(model.Message{
			ID:     targetID,
			UserID: targetAuthorID,
			ChatID: chatID,
			Text:   "original",
		})
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Common})
		chatUserService.logins[requesterID] = "requester"
		chatUserService.logins[targetAuthorID] = "author"
		dispatcher := &fakeDispatcher{}
		service := New(repo, &fakeChatService{exists: true}, chatUserService, dispatcher, 4096)

		message, err := service.CreateMessage(context.Background(), requesterID, chatID, "reply", &targetID)
		require.NoError(t, err)
		require.NotNil(t, message.ReplyToMessageID)
		require.Equal(t, targetID, *message.ReplyToMessageID)
		require.NotNil(t, message.ReplyTo)
		require.Equal(t, targetID, message.ReplyTo.ID)
		require.Equal(t, targetAuthorID, message.ReplyTo.UserID)
		require.Equal(t, "author", message.ReplyTo.UserName)
		require.Equal(t, "original", message.ReplyTo.Text)

		require.Len(t, dispatcher.events, 1)
		payload, ok := dispatcher.events[0].event.Payload.(event.CreateMsgEvent)
		require.True(t, ok)
		require.NotNil(t, payload.ReplyTo)
		require.Equal(t, targetID, payload.ReplyTo.MsgID)
		require.Equal(t, "author", payload.ReplyTo.UserName)
		require.Equal(t, "original", payload.ReplyTo.Text)
	})

	t.Run("other chat", func(t *testing.T) {
		repo := newFakeMessageRepository(model.Message{
			ID:     targetID,
			UserID: targetAuthorID,
			ChatID: otherChatID,
			Text:   "original",
		})
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Common})
		service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

		_, err := service.CreateMessage(context.Background(), requesterID, chatID, "reply", &targetID)
		require.ErrorIs(t, err, errs.ErrMsgNotFound)
		require.Zero(t, repo.createCalls)
	})

	t.Run("missing target", func(t *testing.T) {
		repo := newFakeMessageRepository()
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: model.Common})
		service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

		_, err := service.CreateMessage(context.Background(), requesterID, chatID, "reply", &targetID)
		require.ErrorIs(t, err, errs.ErrMsgNotFound)
		require.Zero(t, repo.createCalls)
	})
}

func TestForwardMessage(t *testing.T) {
	sourceChatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000350")
	targetChatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000351")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000352")
	sourceAuthorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000353")
	sourceMessageID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000354")

	repo := newFakeMessageRepository(model.Message{
		ID:     sourceMessageID,
		UserID: sourceAuthorID,
		ChatID: sourceChatID,
		Text:   "original",
	})
	chatUserService := newFakeChatUserService()
	chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: sourceChatID, Role: model.Common})
	chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: targetChatID, Role: model.Common})
	chatUserService.logins[requesterID] = "requester"
	chatUserService.logins[sourceAuthorID] = "author"
	dispatcher := &fakeDispatcher{}
	service := New(repo, &fakeChatService{exists: true}, chatUserService, dispatcher, 4096)

	message, err := service.ForwardMessage(context.Background(), requesterID, targetChatID, sourceMessageID)
	require.NoError(t, err)
	require.Equal(t, requesterID, message.UserID)
	require.Equal(t, targetChatID, message.ChatID)
	require.Equal(t, "original", message.Text)
	require.NotNil(t, message.ForwardedFrom)
	require.Equal(t, sourceAuthorID, message.ForwardedFrom.UserID)
	require.Equal(t, "author", message.ForwardedFrom.UserName)
	require.Nil(t, message.ReplyTo)
	require.Equal(t, 1, repo.createCalls)
	require.Len(t, dispatcher.events, 1)

	payload, ok := dispatcher.events[0].event.Payload.(event.CreateMsgEvent)
	require.True(t, ok)
	require.NotNil(t, payload.ForwardedFrom)
	require.Equal(t, sourceAuthorID, payload.ForwardedFrom.UserID)
	require.Equal(t, "author", payload.ForwardedFrom.UserName)
}

func TestForwardMessagePreservesOriginalSender(t *testing.T) {
	sourceChatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000360")
	targetChatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000361")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000362")
	forwarderID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000363")
	originalAuthorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000364")
	sourceMessageID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000365")

	repo := newFakeMessageRepository(model.Message{
		ID:            sourceMessageID,
		UserID:        forwarderID,
		ChatID:        sourceChatID,
		Text:          "already forwarded",
		ForwardedFrom: &model.ForwardedFrom{UserID: originalAuthorID, UserName: "original"},
	})
	chatUserService := newFakeChatUserService()
	chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: sourceChatID, Role: model.Common})
	chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: targetChatID, Role: model.Common})
	chatUserService.logins[requesterID] = "requester"
	chatUserService.logins[originalAuthorID] = "original"
	service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

	message, err := service.ForwardMessage(context.Background(), requesterID, targetChatID, sourceMessageID)
	require.NoError(t, err)
	require.NotNil(t, message.ForwardedFrom)
	require.Equal(t, originalAuthorID, message.ForwardedFrom.UserID)
	require.Equal(t, "original", message.ForwardedFrom.UserName)
}

func TestForwardMessageAccess(t *testing.T) {
	sourceChatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000370")
	targetChatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000371")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000372")
	sourceAuthorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000373")
	sourceMessageID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000374")

	t.Run("not a target chat member", func(t *testing.T) {
		repo := newFakeMessageRepository(model.Message{
			ID: sourceMessageID, UserID: sourceAuthorID, ChatID: sourceChatID, Text: "original",
		})
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: sourceChatID, Role: model.Common})
		service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

		_, err := service.ForwardMessage(context.Background(), requesterID, targetChatID, sourceMessageID)
		require.ErrorIs(t, err, errs.ErrChatNotFound)
		require.Zero(t, repo.createCalls)
	})

	t.Run("not a source chat member", func(t *testing.T) {
		repo := newFakeMessageRepository(model.Message{
			ID: sourceMessageID, UserID: sourceAuthorID, ChatID: sourceChatID, Text: "original",
		})
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: targetChatID, Role: model.Common})
		service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

		_, err := service.ForwardMessage(context.Background(), requesterID, targetChatID, sourceMessageID)
		require.ErrorIs(t, err, errs.ErrMsgNotFound)
		require.Zero(t, repo.createCalls)
	})

	t.Run("missing source message", func(t *testing.T) {
		repo := newFakeMessageRepository()
		chatUserService := newFakeChatUserService()
		chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: targetChatID, Role: model.Common})
		service := New(repo, &fakeChatService{exists: true}, chatUserService, &fakeDispatcher{}, 4096)

		_, err := service.ForwardMessage(context.Background(), requesterID, targetChatID, sourceMessageID)
		require.ErrorIs(t, err, errs.ErrMsgNotFound)
		require.Zero(t, repo.createCalls)
	})
}

func TestUpdateForwardedMessageForbidden(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000380")
	msgID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000381")
	authorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000382")

	repo := newFakeMessageRepository(model.Message{
		ID:            msgID,
		UserID:        authorID,
		ChatID:        chatID,
		Text:          "forwarded",
		ForwardedFrom: &model.ForwardedFrom{UserID: uuid.New(), UserName: "original"},
	})
	service := New(repo, &fakeChatService{exists: true}, newFakeChatUserService(), &fakeDispatcher{}, 4096)

	err := service.UpdateMessage(context.Background(), msgID, "edited", authorID)
	require.ErrorIs(t, err, errs.ErrForbidden)
	require.Zero(t, repo.updateCalls)
}

func TestDeleteMessageAccess(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000320")
	msgID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000321")
	authorID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000322")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000323")

	tests := []struct {
		name              string
		requesterRole     model.Role
		authorRole        model.Role
		requesterInChat   bool
		authorInChat      bool
		requesterIsAuthor bool
		wantErr           error
		wantDeleted       bool
	}{
		{
			name:          "requester is not in chat",
			requesterRole: model.Common,
			authorRole:    model.Common,
			authorInChat:  true,
			wantErr:       errs.ErrChatNotFound,
		},
		{
			name:            "author is not in chat",
			requesterRole:   model.Admin,
			requesterInChat: true,
			wantErr:         errs.ErrUserNotFound,
		},
		{
			name:            "requester has insufficient role",
			requesterRole:   model.Common,
			authorRole:      model.Admin,
			requesterInChat: true,
			authorInChat:    true,
			wantErr:         errs.ErrForbidden,
		},
		{
			name:            "requester role is equal to author role",
			requesterRole:   model.Admin,
			authorRole:      model.Admin,
			requesterInChat: true,
			authorInChat:    true,
			wantErr:         errs.ErrForbidden,
		},
		{
			name:            "moderator deletes another user message",
			requesterRole:   model.Admin,
			authorRole:      model.Common,
			requesterInChat: true,
			authorInChat:    true,
			wantDeleted:     true,
		},
		{
			name:              "author deletes own message",
			requesterRole:     model.Common,
			authorRole:        model.Common,
			requesterIsAuthor: true,
			wantDeleted:       true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			author := authorID
			if tt.requesterIsAuthor {
				author = requesterID
			}
			repo := newFakeMessageRepository(model.Message{
				ID:     msgID,
				UserID: author,
				ChatID: chatID,
				Text:   "hello",
			})
			chatUserService := newFakeChatUserService()
			if tt.requesterInChat {
				chatUserService.addChatUser(model.ChatUser{ID: requesterID, ChatID: chatID, Role: tt.requesterRole})
			}
			if tt.authorInChat {
				chatUserService.addChatUser(model.ChatUser{ID: author, ChatID: chatID, Role: tt.authorRole})
			}
			dispatcher := &fakeDispatcher{}
			service := New(repo, &fakeChatService{exists: true}, chatUserService, dispatcher, 4096)

			err := service.DeleteMessage(context.Background(), msgID, requesterID)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				require.Zero(t, repo.deleteCalls)
				require.Empty(t, dispatcher.events)
				return
			}

			require.NoError(t, err)
			require.True(t, tt.wantDeleted, "test case does not expect deletion")
			require.Equal(t, 1, repo.deleteCalls)
		})
	}

	t.Run("missing message", func(t *testing.T) {
		repo := newFakeMessageRepository()
		service := New(repo, &fakeChatService{exists: true}, newFakeChatUserService(), &fakeDispatcher{}, 4096)

		err := service.DeleteMessage(context.Background(), msgID, requesterID)
		require.ErrorIs(t, err, errs.ErrMsgNotFound)
		require.Zero(t, repo.deleteCalls)
	})
}
