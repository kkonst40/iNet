package chat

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

type fakeChatService struct {
	getChat    model.Chat
	getChatErr error

	userChats    []model.Chat
	userChatsErr error
	lastFilter   model.ChatFilter

	createdChat     model.Chat
	createErr       error
	lastName        string
	lastUsers       []string
	lastRequesterID uuid.UUID
	updateNameErr   error
	deleteChatErr   error
}

func (s *fakeChatService) GetChat(context.Context, uuid.UUID) (model.Chat, error) {
	return s.getChat, s.getChatErr
}

func (s *fakeChatService) GetUserChats(_ context.Context, _ uuid.UUID, filter model.ChatFilter) ([]model.Chat, error) {
	s.lastFilter = filter
	return s.userChats, s.userChatsErr
}

func (s *fakeChatService) CreatePersonalChat(_ context.Context, _ uuid.UUID, userName string) (model.Chat, error) {
	s.lastName = userName
	return s.createdChat, s.createErr
}

func (s *fakeChatService) CreateGroupChat(_ context.Context, name string, userNames []string, requesterID uuid.UUID) (model.Chat, error) {
	s.lastName = name
	s.lastUsers = append([]string(nil), userNames...)
	s.lastRequesterID = requesterID
	return s.createdChat, s.createErr
}

func (s *fakeChatService) UpdateChatName(context.Context, uuid.UUID, string, uuid.UUID) error {
	return s.updateNameErr
}

func (s *fakeChatService) DeleteChat(context.Context, uuid.UUID, uuid.UUID) error {
	return s.deleteChatErr
}

func newRequestWithUser(method, target, body string) *http.Request {
	request := testutil.NewJSONRequest(method, target, body)
	request = testutil.WithContext(request, auth.ContextWithUserID(request.Context(), testutil.UserID))

	return request
}

func TestGetChat(t *testing.T) {
	service := &fakeChatService{getChat: testutil.NewChat(testutil.ChatID, "team", true)}
	handler := New(service, apihandler.NewValidator())

	request := newRequestWithUser(http.MethodGet, "/chats/"+testutil.ChatID.String(), "")
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()
	handler.GetChat(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code)

	var response struct {
		ID      uuid.UUID `json:"id"`
		Name    string    `json:"name"`
		IsGroup bool      `json:"is_group"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, testutil.ChatID, response.ID)
	require.Equal(t, "team", response.Name)
	require.True(t, response.IsGroup)
}

func TestGetChat_InvalidUUID(t *testing.T) {
	handler := New(&fakeChatService{}, apihandler.NewValidator())
	request := newRequestWithUser(http.MethodGet, "/chats/not-a-uuid", "")
	request.SetPathValue("chatId", "not-a-uuid")
	recorder := httptest.NewRecorder()

	handler.GetChat(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestGetChats_Filters(t *testing.T) {
	tests := []struct {
		query      string
		wantFilter model.ChatFilter
	}{
		{query: "", wantFilter: model.AllChats},
		{query: "?filter=personal", wantFilter: model.PersonalChats},
		{query: "?filter=group", wantFilter: model.GroupChats},
	}

	for _, tt := range tests {
		service := &fakeChatService{userChats: []model.Chat{testutil.NewChat(testutil.ChatID, "chat", false)}}
		handler := New(service, apihandler.NewValidator())
		request := newRequestWithUser(http.MethodGet, "/chats"+tt.query, "")
		recorder := httptest.NewRecorder()

		handler.GetChats(recorder, request)

		require.Equal(t, http.StatusOK, recorder.Code)
		require.Equal(t, tt.wantFilter, service.lastFilter)
	}
}

func TestCreateGroupChat(t *testing.T) {
	service := &fakeChatService{createdChat: testutil.NewChat(testutil.ChatID, "team", true)}
	handler := New(service, apihandler.NewValidator())
	request := newRequestWithUser(http.MethodPost, "/chats/group", `{"name":"team","user_names":["alice"]}`)
	recorder := httptest.NewRecorder()

	handler.CreateGroupChat(recorder, request)

	require.Equal(t, http.StatusCreated, recorder.Code)
	require.Equal(t, "/chats/"+testutil.ChatID.String(), recorder.Header().Get("Location"))
	require.Equal(t, "team", service.lastName)
	require.Equal(t, []string{"alice"}, service.lastUsers)
	require.Equal(t, testutil.UserID, service.lastRequesterID)
}

func TestCreateGroupChat_Validation(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "malformed JSON", body: `{`},
		{name: "unknown field", body: `{"name":"team","user_names":["alice"],"extra":true}`},
		{name: "missing name", body: `{"user_names":["alice"]}`},
		{name: "missing users", body: `{"name":"team"}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := New(&fakeChatService{}, apihandler.NewValidator())
			request := newRequestWithUser(http.MethodPost, "/chats/group", tt.body)
			recorder := httptest.NewRecorder()

			handler.CreateGroupChat(recorder, request)

			require.Equal(t, http.StatusBadRequest, recorder.Code)
		})
	}
}

func TestCreatePersonalChat(t *testing.T) {
	service := &fakeChatService{createdChat: testutil.NewChat(testutil.ChatID, "", false)}
	handler := New(service, apihandler.NewValidator())
	request := newRequestWithUser(http.MethodPost, "/chats/personal", `{"user_name":"alice"}`)
	recorder := httptest.NewRecorder()

	handler.CreatePersonalChat(recorder, request)

	require.Equal(t, http.StatusCreated, recorder.Code)
	require.Equal(t, "alice", service.lastName)
}

func TestCreatePersonalChat_Validation(t *testing.T) {
	handler := New(&fakeChatService{}, apihandler.NewValidator())
	request := newRequestWithUser(http.MethodPost, "/chats/personal", `{}`)
	recorder := httptest.NewRecorder()

	handler.CreatePersonalChat(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestUpdateChatName(t *testing.T) {
	handler := New(&fakeChatService{}, apihandler.NewValidator())
	request := newRequestWithUser(http.MethodPut, "/chats/"+testutil.ChatID.String(), `{"name":"new name"}`)
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.UpdateChatName(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestUpdateChatName_InvalidUUID(t *testing.T) {
	handler := New(&fakeChatService{}, apihandler.NewValidator())
	request := newRequestWithUser(http.MethodPut, "/chats/bad", `{"name":"new name"}`)
	request.SetPathValue("chatId", "bad")
	recorder := httptest.NewRecorder()

	handler.UpdateChatName(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestUpdateChatName_Validation(t *testing.T) {
	handler := New(&fakeChatService{}, apihandler.NewValidator())
	request := newRequestWithUser(http.MethodPut, "/chats/"+testutil.ChatID.String(), `{}`)
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.UpdateChatName(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestDeleteChat(t *testing.T) {
	handler := New(&fakeChatService{}, apihandler.NewValidator())
	request := newRequestWithUser(http.MethodDelete, "/chats/"+testutil.ChatID.String(), "")
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.DeleteChat(recorder, request)

	require.Equal(t, http.StatusNoContent, recorder.Code)
}

func TestDeleteChat_InvalidUUID(t *testing.T) {
	handler := New(&fakeChatService{}, apihandler.NewValidator())
	request := newRequestWithUser(http.MethodDelete, "/chats/bad", "")
	request.SetPathValue("chatId", "bad")
	recorder := httptest.NewRecorder()

	handler.DeleteChat(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestGetChat_ServiceError(t *testing.T) {
	handler := New(&fakeChatService{getChatErr: errs.ErrChatNotFound}, apihandler.NewValidator())
	request := newRequestWithUser(http.MethodGet, "/chats/"+testutil.ChatID.String(), "")
	request.SetPathValue("chatId", testutil.ChatID.String())
	recorder := httptest.NewRecorder()

	handler.GetChat(recorder, request)

	require.Equal(t, http.StatusNotFound, recorder.Code)
}
