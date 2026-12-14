package message

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	apihandler "github.com/kkonst40/svc-chat/internal/api/handler"
	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/service/auth"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

type fakeMessageService struct {
	messages    []model.Message
	messagesErr error
	lastChatID  uuid.UUID
	lastFrom    uuid.UUID
	lastCount   int64
	lastUserID  uuid.UUID

	createErr  error
	updateErr  error
	deleteErr  error
	forwardErr error
	lastText   string

	lastReplyToMessageID *uuid.UUID
	lastSourceMessageID  uuid.UUID
	lastAttachmentIDs    []uuid.UUID
}

func (s *fakeMessageService) GetChatMessages(
	_ context.Context,
	chatID uuid.UUID,
	from uuid.UUID,
	count int64,
	requesterID uuid.UUID,
) ([]model.Message, error) {
	s.lastChatID = chatID
	s.lastFrom = from
	s.lastCount = count
	s.lastUserID = requesterID
	return s.messages, s.messagesErr
}

func (s *fakeMessageService) CreateMessage(
	_ context.Context,
	userID uuid.UUID,
	_ uuid.UUID,
	text string,
	replyToMessageID *uuid.UUID,
	attachmentIDs ...[]uuid.UUID,
) (*model.Message, error) {
	s.lastUserID = userID
	s.lastText = text
	s.lastReplyToMessageID = replyToMessageID
	if len(attachmentIDs) > 0 {
		s.lastAttachmentIDs = attachmentIDs[0]
	}
	return &model.Message{}, s.createErr
}

func (s *fakeMessageService) ForwardMessage(_ context.Context, requesterID, targetChatID, sourceMessageID uuid.UUID) (*model.Message, error) {
	s.lastUserID = requesterID
	s.lastChatID = targetChatID
	s.lastSourceMessageID = sourceMessageID
	return &model.Message{}, s.forwardErr
}

func (s *fakeMessageService) UpdateMessage(_ context.Context, _ uuid.UUID, text string, _ uuid.UUID) error {
	s.lastText = text
	return s.updateErr
}

func (s *fakeMessageService) DeleteMessage(context.Context, uuid.UUID, uuid.UUID) error {
	return s.deleteErr
}

func newMessageRequest(method, target, body string) *http.Request {
	request := testutil.NewJSONRequest(method, target, body)
	return testutil.WithContext(request, auth.ContextWithUserID(request.Context(), testutil.UserID))
}

func TestGetChatMessages(t *testing.T) {
	service := &fakeMessageService{messages: []model.Message{
		testutil.NewMessage(testutil.MessageID, testutil.UserID, testutil.ChatID, "hello"),
	}}
	handler := New(service, apihandler.NewValidator())
	request := newMessageRequest(
		http.MethodGet,
		"/chats/"+testutil.ChatID.String()+"/messages?count=5",
		"",
	)
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.GetChatMessages(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, testutil.ChatID, service.lastChatID)
	require.Equal(t, int64(5), service.lastCount)
	require.Equal(t, testutil.UserID, service.lastUserID)

	var response struct {
		Messages []struct {
			ID   uuid.UUID `json:"id"`
			Text string    `json:"text"`
		} `json:"messages"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Len(t, response.Messages, 1)
	require.Equal(t, "hello", response.Messages[0].Text)
}

func TestGetChatMessages_InvalidUUID(t *testing.T) {
	handler := New(&fakeMessageService{}, apihandler.NewValidator())
	request := newMessageRequest(http.MethodGet, "/chats/bad/messages", "")
	request.SetPathValue("chatId", "bad")
	recorder := httptest.NewRecorder()

	handler.GetChatMessages(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestGetChatMessages_FromAndDefaultCount(t *testing.T) {
	service := &fakeMessageService{}
	handler := New(service, apihandler.NewValidator())
	request := newMessageRequest(
		http.MethodGet,
		"/chats/"+testutil.ChatID.String()+"/messages?from="+testutil.MessageID.String(),
		"",
	)
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.GetChatMessages(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, testutil.MessageID, service.lastFrom)
	require.Equal(t, defaultCount, service.lastCount)
}

func TestGetChatMessages_ServiceError(t *testing.T) {
	handler := New(&fakeMessageService{messagesErr: errs.ErrChatNotFound}, apihandler.NewValidator())
	request := newMessageRequest(http.MethodGet, "/chats/"+testutil.ChatID.String()+"/messages", "")
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.GetChatMessages(recorder, request)

	require.Equal(t, http.StatusNotFound, recorder.Code)
}

func TestCreateMessage(t *testing.T) {
	service := &fakeMessageService{}
	handler := New(service, apihandler.NewValidator())
	request := newMessageRequest(http.MethodPost, "/chats/"+testutil.ChatID.String()+"/messages", `{"text":"hello"}`)
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.CreateMessage(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
	require.Equal(t, "hello", service.lastText)
	require.Equal(t, testutil.UserID, service.lastUserID)
}

func TestGetChatMessages_ReplyTo(t *testing.T) {
	message := testutil.NewMessage(testutil.MessageID, testutil.UserID, testutil.ChatID, "reply")
	message.ReplyTo = &model.MessagePreview{
		ID:       testutil.MessageID,
		UserID:   testutil.OtherUserID,
		UserName: "bob",
		Text:     "original",
	}
	service := &fakeMessageService{messages: []model.Message{message}}
	handler := New(service, apihandler.NewValidator())
	request := newMessageRequest(http.MethodGet, "/chats/"+testutil.ChatID.String()+"/messages", "")
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.GetChatMessages(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response struct {
		Messages []struct {
			ReplyTo *struct {
				ID       uuid.UUID `json:"id"`
				UserID   uuid.UUID `json:"user_id"`
				UserName string    `json:"user_name"`
				Text     string    `json:"text"`
			} `json:"reply_to"`
		} `json:"messages"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Len(t, response.Messages, 1)
	require.NotNil(t, response.Messages[0].ReplyTo)
	require.Equal(t, testutil.OtherUserID, response.Messages[0].ReplyTo.UserID)
	require.Equal(t, "bob", response.Messages[0].ReplyTo.UserName)
	require.Equal(t, "original", response.Messages[0].ReplyTo.Text)
}

func TestCreateMessageWithReply(t *testing.T) {
	service := &fakeMessageService{}
	handler := New(service, apihandler.NewValidator())
	body := `{"text":"hello","reply_to_message_id":"` + testutil.MessageID.String() + `"}`
	request := newMessageRequest(http.MethodPost, "/chats/"+testutil.ChatID.String()+"/messages", body)
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.CreateMessage(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
	require.NotNil(t, service.lastReplyToMessageID)
	require.Equal(t, testutil.MessageID, *service.lastReplyToMessageID)
}

func TestCreateMessage_Validation(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "malformed JSON", body: `{`},
		{name: "unknown field", body: `{"text":"hello","extra":1}`},
		{
			name: "too many attachments",
			body: `{"text":"","attachment_ids":["018f95a6-8d28-7000-8000-000000000001","018f95a6-8d28-7000-8000-000000000002","018f95a6-8d28-7000-8000-000000000003","018f95a6-8d28-7000-8000-000000000004","018f95a6-8d28-7000-8000-000000000005","018f95a6-8d28-7000-8000-000000000006"]}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := New(&fakeMessageService{}, apihandler.NewValidator())
			request := newMessageRequest(http.MethodPost, "/chats/"+testutil.ChatID.String()+"/messages", tt.body)
			request.SetPathValue("chatId", testutil.ChatID.String())
			recorder := httptest.NewRecorder()

			handler.CreateMessage(recorder, request)

			require.Equal(t, http.StatusBadRequest, recorder.Code)
		})
	}
}

func TestCreateMessage_InvalidUUID(t *testing.T) {
	handler := New(&fakeMessageService{}, apihandler.NewValidator())
	request := newMessageRequest(http.MethodPost, "/chats/bad/messages", `{"text":"hello"}`)
	request.SetPathValue("chatId", "bad")
	recorder := httptest.NewRecorder()

	handler.CreateMessage(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestCreateMessage_ServiceError(t *testing.T) {
	handler := New(&fakeMessageService{createErr: errs.ErrForbidden}, apihandler.NewValidator())
	request := newMessageRequest(http.MethodPost, "/chats/"+testutil.ChatID.String()+"/messages", `{"text":"hello"}`)
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.CreateMessage(recorder, request)

	require.Equal(t, http.StatusForbidden, recorder.Code)
}

func TestGetChatMessages_ForwardedFrom(t *testing.T) {
	message := testutil.NewMessage(testutil.MessageID, testutil.UserID, testutil.ChatID, "forwarded")
	message.ForwardedFrom = &model.ForwardedFrom{UserID: testutil.OtherUserID, UserName: "bob"}
	service := &fakeMessageService{messages: []model.Message{message}}
	handler := New(service, apihandler.NewValidator())
	request := newMessageRequest(http.MethodGet, "/chats/"+testutil.ChatID.String()+"/messages", "")
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.GetChatMessages(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response struct {
		Messages []struct {
			ForwardedFrom *struct {
				UserID   uuid.UUID `json:"user_id"`
				UserName string    `json:"user_name"`
			} `json:"forwarded_from"`
		} `json:"messages"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Len(t, response.Messages, 1)
	require.NotNil(t, response.Messages[0].ForwardedFrom)
	require.Equal(t, testutil.OtherUserID, response.Messages[0].ForwardedFrom.UserID)
	require.Equal(t, "bob", response.Messages[0].ForwardedFrom.UserName)
}

func TestForwardMessage(t *testing.T) {
	service := &fakeMessageService{}
	handler := New(service, apihandler.NewValidator())
	body := `{"message_id":"` + testutil.MessageID.String() + `"}`
	request := newMessageRequest(http.MethodPost, "/chats/"+testutil.ChatID.String()+"/messages/forward", body)
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.ForwardMessage(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
	require.Equal(t, testutil.UserID, service.lastUserID)
	require.Equal(t, testutil.ChatID, service.lastChatID)
	require.Equal(t, testutil.MessageID, service.lastSourceMessageID)
}

func TestForwardMessage_Validation(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "malformed JSON", body: `{`},
		{name: "missing message ID", body: `{}`},
		{name: "unknown field", body: `{"message_id":"` + testutil.MessageID.String() + `","extra":1}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := New(&fakeMessageService{}, apihandler.NewValidator())
			request := newMessageRequest(http.MethodPost, "/chats/"+testutil.ChatID.String()+"/messages/forward", tt.body)
			request.SetPathValue("chatId", testutil.ChatID.String())
			recorder := httptest.NewRecorder()

			handler.ForwardMessage(recorder, request)

			require.Equal(t, http.StatusBadRequest, recorder.Code)
		})
	}
}

func TestForwardMessage_ServiceError(t *testing.T) {
	handler := New(&fakeMessageService{forwardErr: errs.ErrMsgNotFound}, apihandler.NewValidator())
	body := `{"message_id":"` + testutil.MessageID.String() + `"}`
	request := newMessageRequest(http.MethodPost, "/chats/"+testutil.ChatID.String()+"/messages/forward", body)
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.ForwardMessage(recorder, request)

	require.Equal(t, http.StatusNotFound, recorder.Code)
}

func TestUpdateMessage(t *testing.T) {
	service := &fakeMessageService{}
	handler := New(service, apihandler.NewValidator())
	request := newMessageRequest(http.MethodPut, "/messages/"+testutil.MessageID.String(), `{"text":"edited"}`)
	request.SetPathValue("msgId", testutil.MessageID.String())
	recorder := httptest.NewRecorder()

	handler.UpdateMessage(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
	require.Equal(t, "edited", service.lastText)
}

func TestUpdateMessage_InvalidUUID(t *testing.T) {
	handler := New(&fakeMessageService{}, apihandler.NewValidator())
	request := newMessageRequest(http.MethodPut, "/messages/bad", `{"text":"edited"}`)
	request.SetPathValue("msgId", "bad")
	recorder := httptest.NewRecorder()

	handler.UpdateMessage(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestDeleteMessage(t *testing.T) {
	handler := New(&fakeMessageService{}, apihandler.NewValidator())
	request := newMessageRequest(http.MethodDelete, "/messages/"+testutil.MessageID.String(), "")
	request.SetPathValue("msgId", testutil.MessageID.String())
	recorder := httptest.NewRecorder()

	handler.DeleteMessage(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestDeleteMessage_InvalidUUID(t *testing.T) {
	handler := New(&fakeMessageService{}, apihandler.NewValidator())
	request := newMessageRequest(http.MethodDelete, "/messages/bad", "")
	request.SetPathValue("msgId", "bad")
	recorder := httptest.NewRecorder()

	handler.DeleteMessage(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}
