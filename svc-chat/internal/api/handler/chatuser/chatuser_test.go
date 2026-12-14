package chatuser

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/stretchr/testify/require"

	"github.com/kkonst40/svc-chat/internal/api/handler"
	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/service/auth"
)

type fakeChatUserService struct {
	getChatUsersErr error
	addChatUsersErr error
	updateRoleErr   error
	deleteChatErr   error
}

func (s *fakeChatUserService) GetChatUsers(context.Context, uuid.UUID, uuid.UUID) ([]model.ChatUser, error) {
	return nil, s.getChatUsersErr
}

func (s *fakeChatUserService) GetUserInfos(context.Context, []uuid.UUID) (map[uuid.UUID]model.UserInfo, error) {
	return map[uuid.UUID]model.UserInfo{}, nil
}

func (s *fakeChatUserService) AddChatUsers(context.Context, uuid.UUID, []string, uuid.UUID) error {
	return s.addChatUsersErr
}

func (s *fakeChatUserService) UpdateChatUserRole(context.Context, uuid.UUID, uuid.UUID, model.Role, uuid.UUID) error {
	return s.updateRoleErr
}

func (s *fakeChatUserService) DeleteChatUser(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return s.deleteChatErr
}

func TestHandlerSuccessStatusCodes(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000410")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000411")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000412")

	tests := []struct {
		name         string
		body         string
		call         func(*Handler, http.ResponseWriter, *http.Request)
		wantStatus   int
		wantJSONBody bool
	}{
		{
			name: "get users",
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.GetChatUsers(w, r)
			},
			wantStatus:   http.StatusOK,
			wantJSONBody: true,
		},
		{
			name: "add users",
			body: `{"user_names":["alice"]}`,
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.AddChatUsers(w, r)
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "update role",
			body: `{"role":"admin"}`,
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.UpdateChatUserRole(w, r)
			},
			wantStatus: http.StatusOK,
		},
		{
			name: "delete user",
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.DeleteChatUser(w, r)
			},
			wantStatus: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(
				http.MethodPost,
				"/chatusers/"+chatID.String()+"/"+targetID.String(),
				strings.NewReader(tt.body),
			)
			request.SetPathValue("chatId", chatID.String())
			request.SetPathValue("userId", targetID.String())
			request = request.WithContext(auth.ContextWithUserID(request.Context(), requesterID))

			chatUserHandler := New(&fakeChatUserService{}, handler.NewValidator())
			recorder := httptest.NewRecorder()
			tt.call(chatUserHandler, recorder, request)

			require.Equal(t, tt.wantStatus, recorder.Code)
			if tt.wantJSONBody {
				require.Contains(t, recorder.Body.String(), `"users"`)
			}
		})
	}
}

func TestHandlerErrorStatusCodes(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000400")
	targetID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000401")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000402")

	tests := []struct {
		name       string
		body       string
		service    *fakeChatUserService
		call       func(*Handler, http.ResponseWriter, *http.Request)
		wantStatus int
	}{
		{
			name:    "add users validation error",
			body:    `{}`,
			service: &fakeChatUserService{},
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.AddChatUsers(w, r)
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:    "add users forbidden",
			body:    `{"user_names":["user"]}`,
			service: &fakeChatUserService{addChatUsersErr: errs.ErrForbidden},
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.AddChatUsers(w, r)
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:    "add users chat not found",
			body:    `{"user_names":["user"]}`,
			service: &fakeChatUserService{addChatUsersErr: errs.ErrChatNotFound},
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.AddChatUsers(w, r)
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:    "add users conflict",
			body:    `{"user_names":["user"]}`,
			service: &fakeChatUserService{addChatUsersErr: errs.ErrConflict},
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.AddChatUsers(w, r)
			},
			wantStatus: http.StatusConflict,
		},
		{
			name:    "update role invalid role",
			body:    `{"role":"superadmin"}`,
			service: &fakeChatUserService{},
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.UpdateChatUserRole(w, r)
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:    "update role forbidden",
			body:    `{"role":"admin"}`,
			service: &fakeChatUserService{updateRoleErr: errs.ErrForbidden},
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.UpdateChatUserRole(w, r)
			},
			wantStatus: http.StatusForbidden,
		},
		{
			name:    "delete user not found",
			service: &fakeChatUserService{deleteChatErr: errs.ErrChatNotFound},
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.DeleteChatUser(w, r)
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:    "delete user conflict",
			service: &fakeChatUserService{deleteChatErr: errs.ErrConflict},
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.DeleteChatUser(w, r)
			},
			wantStatus: http.StatusConflict,
		},
		{
			name:    "get users not found",
			service: &fakeChatUserService{getChatUsersErr: errs.ErrChatNotFound},
			call: func(h *Handler, w http.ResponseWriter, r *http.Request) {
				h.GetChatUsers(w, r)
			},
			wantStatus: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			method := http.MethodPost
			if tt.body == "" {
				method = http.MethodDelete
			}
			request := httptest.NewRequest(method, "/chatusers/"+chatID.String()+"/"+targetID.String(), strings.NewReader(tt.body))
			request.SetPathValue("chatId", chatID.String())
			request.SetPathValue("userId", targetID.String())
			request = request.WithContext(auth.ContextWithUserID(request.Context(), requesterID))

			chatUserHandler := New(tt.service, handler.NewValidator())
			recorder := httptest.NewRecorder()
			tt.call(chatUserHandler, recorder, request)

			require.Equal(t, tt.wantStatus, recorder.Code)
		})
	}
}

func TestUpdateChatUserRoleReportsAllowedValues(t *testing.T) {
	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000420")
	userID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000421")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000422")

	request := httptest.NewRequest(
		http.MethodPut,
		"/chatusers/"+chatID.String()+"/"+userID.String(),
		strings.NewReader(`{"role":"superadmin"}`),
	)
	request.SetPathValue("chatId", chatID.String())
	request.SetPathValue("userId", userID.String())
	request = request.WithContext(auth.ContextWithUserID(request.Context(), requesterID))

	recorder := httptest.NewRecorder()
	New(&fakeChatUserService{}, handler.NewValidator()).UpdateChatUserRole(recorder, request)

	require.Equal(t, http.StatusBadRequest, recorder.Code)

	var response struct {
		Message string `json:"message"`
		Errors  []struct {
			Field    string `json:"field"`
			Rule     string `json:"rule"`
			Expected string `json:"expected"`
		} `json:"errors"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, "request validation failed", response.Message)
	require.Equal(t, []struct {
		Field    string `json:"field"`
		Rule     string `json:"rule"`
		Expected string `json:"expected"`
	}{
		{
			Field:    "role",
			Rule:     "oneof",
			Expected: "one of: common, admin, owner",
		},
	}, response.Errors)
}

func TestAddChatUsersRejectsOversizedRequestBody(t *testing.T) {
	const maxBodyBytes = 16

	chatID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000430")
	requesterID := uuid.MustParse("018f95a6-8d28-7000-8000-000000000431")
	request := httptest.NewRequest(
		http.MethodPost,
		"/chatusers/"+chatID.String(),
		strings.NewReader(`{"user_names":["alice"]}`),
	)
	request.SetPathValue("chatId", chatID.String())
	request = request.WithContext(auth.ContextWithUserID(request.Context(), requesterID))

	recorder := httptest.NewRecorder()
	New(&fakeChatUserService{}, handler.NewValidatorWithMaxBodyBytes(maxBodyBytes)).
		AddChatUsers(recorder, request)

	require.Equal(t, http.StatusRequestEntityTooLarge, recorder.Code)

	var response struct {
		Message string `json:"message"`
		Errors  []struct {
			Field    string `json:"field"`
			Rule     string `json:"rule"`
			Expected string `json:"expected"`
		} `json:"errors"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &response))
	require.Equal(t, "request body too large", response.Message)
	require.Equal(t, []struct {
		Field    string `json:"field"`
		Rule     string `json:"rule"`
		Expected string `json:"expected"`
	}{
		{
			Field:    "body",
			Rule:     "max_bytes",
			Expected: "at most 16 bytes",
		},
	}, response.Errors)
}
