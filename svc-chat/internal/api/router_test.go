package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/stretchr/testify/require"

	apihandler "github.com/kkonst40/svc-chat/internal/api/handler"
	chathandler "github.com/kkonst40/svc-chat/internal/api/handler/chat"
	chatuserhandler "github.com/kkonst40/svc-chat/internal/api/handler/chatuser"
	mediahandler "github.com/kkonst40/svc-chat/internal/api/handler/media"
	messagehandler "github.com/kkonst40/svc-chat/internal/api/handler/message"
	wshandler "github.com/kkonst40/svc-chat/internal/api/handler/ws"
	wstickethandler "github.com/kkonst40/svc-chat/internal/api/handler/wsticket"
	"github.com/kkonst40/svc-chat/internal/api/limit/conntracker"
	"github.com/kkonst40/svc-chat/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-chat/internal/config"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/hub"
	"github.com/kkonst40/svc-chat/internal/service/auth"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

type routerChatService struct{}

func (routerChatService) GetChat(context.Context, uuid.UUID) (model.Chat, error) {
	return testutil.NewChat(testutil.ChatID, "chat", true), nil
}

func (routerChatService) GetUserChats(context.Context, uuid.UUID, model.ChatFilter) ([]model.Chat, error) {
	return []model.Chat{}, nil
}

func (routerChatService) CreatePersonalChat(context.Context, uuid.UUID, string) (model.Chat, error) {
	return testutil.NewChat(testutil.ChatID, "", false), nil
}

func (routerChatService) CreateGroupChat(context.Context, string, []string, uuid.UUID) (model.Chat, error) {
	return testutil.NewChat(testutil.ChatID, "team", true), nil
}

func (routerChatService) UpdateChatName(context.Context, uuid.UUID, string, uuid.UUID) error {
	return nil
}

func (routerChatService) DeleteChat(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}

type routerMessageService struct{}

func (routerMessageService) GetChatMessages(context.Context, uuid.UUID, uuid.UUID, int64, uuid.UUID) ([]model.Message, error) {
	return []model.Message{}, nil
}

func (routerMessageService) CreateMessage(
	context.Context,
	uuid.UUID,
	uuid.UUID,
	string,
	*uuid.UUID,
	...[]uuid.UUID,
) (*model.Message, error) {
	return &model.Message{ID: testutil.MessageID}, nil
}

func (routerMessageService) ForwardMessage(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*model.Message, error) {
	return &model.Message{ID: testutil.MessageID}, nil
}

func (routerMessageService) UpdateMessage(context.Context, uuid.UUID, string, uuid.UUID) error {
	return nil
}

func (routerMessageService) DeleteMessage(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}

type routerMediaService struct{}

func (routerMediaService) GetContent(
	context.Context,
	uuid.UUID,
	uuid.UUID,
	string,
) (model.MediaContent, error) {
	return model.MediaContent{}, nil
}

type routerChatUserService struct{}

func (routerChatUserService) GetChatUsers(context.Context, uuid.UUID, uuid.UUID) ([]model.ChatUser, error) {
	return []model.ChatUser{}, nil
}

func (routerChatUserService) GetUserInfos(context.Context, []uuid.UUID) (map[uuid.UUID]model.UserInfo, error) {
	return map[uuid.UUID]model.UserInfo{}, nil
}

func (routerChatUserService) AddChatUsers(context.Context, uuid.UUID, []string, uuid.UUID) error {
	return nil
}

func (routerChatUserService) UpdateChatUserRole(context.Context, uuid.UUID, uuid.UUID, model.Role, uuid.UUID) error {
	return nil
}

func (routerChatUserService) DeleteChatUser(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}

const (
	routerSecret   = "router-secret"
	routerIssuer   = "router-issuer"
	routerAudience = "router-audience"
)

type allowAllLimiter struct{}

func (allowAllLimiter) Allow(context.Context, string, string, ratelimiter.Rule) (ratelimiter.Decision, error) {
	return ratelimiter.Decision{Allowed: true, Limit: 1000, Remaining: 999}, nil
}

func newTestRouter(t *testing.T) (http.Handler, string) {
	t.Helper()

	cfg := &config.Config{
		RequestTimeoutSeconds: 5,
		JWT: config.JWTConfig{
			SecretKey: routerSecret,
			Issuer:    routerIssuer,
			Audience:  routerAudience,
		},
		RateLimiter: config.RateLimiterConfig{
			Read:    config.RateLimitRuleConfig{RPS: 1000, Burst: 1000},
			Write:   config.RateLimitRuleConfig{RPS: 1000, Burst: 1000},
			Content: config.RateLimitRuleConfig{RPS: 1000, Burst: 1000},
			Heavy:   config.RateLimitRuleConfig{RPS: 1000, Burst: 1000},
		},
	}

	limiter := allowAllLimiter{}

	validator := apihandler.NewValidator()
	chatHandler := chathandler.New(routerChatService{}, validator)
	messageHandler := messagehandler.New(routerMessageService{}, validator)
	chatMediaHandler := mediahandler.New(routerMediaService{})
	chatUserHandler := chatuserhandler.New(routerChatUserService{}, validator)
	wsHandler := wshandler.New(hub.NewHub(), conntracker.New(10))
	wsTicketHandler := wstickethandler.New(nil)

	token := testutil.SignToken(t, testutil.TokenOptions{
		Secret:    routerSecret,
		Issuer:    routerIssuer,
		Audience:  routerAudience,
		UserID:    testutil.UserID,
		SessionID: testutil.SessionID,
		ExpiresAt: time.Now().Add(time.Hour),
	})

	return NewRouter(
		chatHandler,
		chatUserHandler,
		messageHandler,
		chatMediaHandler,
		wsHandler,
		wsTicketHandler,
		auth.NewTokenValidator(cfg),
		nil,
		limiter,
		cfg,
	), token
}

func TestRouter_AuthRequired(t *testing.T) {
	testutil.CaptureLogger(t)
	router, _ := newTestRouter(t)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/chats", nil))

	require.Equal(t, http.StatusUnauthorized, recorder.Code)
}

func TestRouter_Routes(t *testing.T) {
	testutil.CaptureLogger(t)
	router, token := newTestRouter(t)

	tests := []struct {
		name   string
		method string
		target string
		body   string
		want   int
	}{
		{name: "list chats", method: http.MethodGet, target: "/chats", want: http.StatusOK},
		{name: "get chat", method: http.MethodGet, target: "/chats/" + testutil.ChatID.String(), want: http.StatusOK},
		{
			name: "create group", method: http.MethodPost, target: "/chats/group",
			body: `{"name":"team","user_names":["alice"]}`, want: http.StatusCreated,
		},
		{
			name: "create personal", method: http.MethodPost, target: "/chats/personal",
			body: `{"user_name":"alice"}`, want: http.StatusCreated,
		},
		{name: "rename chat", method: http.MethodPut, target: "/chats/" + testutil.ChatID.String(), body: `{"name":"new"}`, want: http.StatusNoContent},
		{name: "delete chat", method: http.MethodDelete, target: "/chats/" + testutil.ChatID.String(), want: http.StatusNoContent},
		{name: "get users", method: http.MethodGet, target: "/chatusers/" + testutil.ChatID.String(), want: http.StatusOK},
		{
			name: "add users", method: http.MethodPost, target: "/chatusers/" + testutil.ChatID.String(),
			body: `{"user_names":["alice"]}`, want: http.StatusOK,
		},
		{
			name: "update role", method: http.MethodPut,
			target: "/chatusers/" + testutil.ChatID.String() + "/" + testutil.OtherUserID.String(),
			body:   `{"role":"admin"}`, want: http.StatusOK,
		},
		{
			name: "delete user", method: http.MethodDelete,
			target: "/chatusers/" + testutil.ChatID.String() + "/" + testutil.OtherUserID.String(),
			want:   http.StatusOK,
		},
		{name: "get messages", method: http.MethodGet, target: "/chats/" + testutil.ChatID.String() + "/messages", want: http.StatusOK},
		{
			name: "create message", method: http.MethodPost, target: "/chats/" + testutil.ChatID.String() + "/messages",
			body: `{"text":"hello"}`, want: http.StatusNoContent,
		},
		{
			name: "forward message", method: http.MethodPost, target: "/chats/" + testutil.ChatID.String() + "/messages/forward",
			body: `{"message_id":"` + testutil.MessageID.String() + `"}`, want: http.StatusNoContent,
		},
		{
			name: "update message", method: http.MethodPut, target: "/messages/" + testutil.MessageID.String(),
			body: `{"text":"edited"}`, want: http.StatusNoContent,
		},
		{
			name: "delete message", method: http.MethodDelete, target: "/messages/" + testutil.MessageID.String(),
			want: http.StatusNoContent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := testutil.NewJSONRequest(tt.method, tt.target, tt.body)
			testutil.WithBearerAuth(request, token)
			recorder := httptest.NewRecorder()

			router.ServeHTTP(recorder, request)

			require.Equal(t, tt.want, recorder.Code, "body=%s", recorder.Body.String())
		})
	}
}

func TestRouter_NotFoundAndMethodNotAllowed(t *testing.T) {
	testutil.CaptureLogger(t)
	router, token := newTestRouter(t)

	t.Run("not found", func(t *testing.T) {
		request := testutil.NewJSONRequest(http.MethodGet, "/unknown", "")
		testutil.WithBearerAuth(request, token)
		recorder := httptest.NewRecorder()

		router.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusNotFound, recorder.Code)
	})

	t.Run("method not allowed", func(t *testing.T) {
		request := testutil.NewJSONRequest(http.MethodPatch, "/chats", "")
		testutil.WithBearerAuth(request, token)
		recorder := httptest.NewRecorder()

		router.ServeHTTP(recorder, request)

		require.Equal(t, http.StatusMethodNotAllowed, recorder.Code)
	})
}

func TestRouter_RequestID(t *testing.T) {
	testutil.CaptureLogger(t)
	router, token := newTestRouter(t)
	requestID := "018f95a6-8d28-7000-8000-000000000008"

	request := testutil.NewJSONRequest(http.MethodGet, "/chats", "")
	testutil.WithBearerAuth(request, token)
	request.Header.Set("X-Request-ID", requestID)
	recorder := httptest.NewRecorder()

	router.ServeHTTP(recorder, request)

	require.Equal(t, requestID, recorder.Header().Get("X-Request-ID"))
}

func TestRouter_AuthFailureHasRequestID(t *testing.T) {
	testutil.CaptureLogger(t)
	router, _ := newTestRouter(t)

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/chats", nil))

	require.NotEmpty(t, recorder.Header().Get("X-Request-ID"))
}
