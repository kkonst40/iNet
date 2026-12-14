package chatuser

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/api/dto"
	"github.com/kkonst40/svc-chat/internal/api/handler"
	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/service/auth"
)

type Handler struct {
	chatUserService ChatUserService
	validate        *handler.RequestValidator
}

type ChatUserService interface {
	GetChatUsers(ctx context.Context, chatID uuid.UUID, requesterID uuid.UUID) ([]model.ChatUser, error)
	GetUserInfos(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]model.UserInfo, error)
	AddChatUsers(ctx context.Context, chatID uuid.UUID, userNames []string, requesterID uuid.UUID) error
	UpdateChatUserRole(ctx context.Context, chatID uuid.UUID, userID uuid.UUID, newRole model.Role, requesterID uuid.UUID) error
	DeleteChatUser(ctx context.Context, chatID uuid.UUID, userID uuid.UUID, requesterID uuid.UUID) error
}

func New(newChatUserService ChatUserService, validate *handler.RequestValidator) *Handler {
	return &Handler{
		chatUserService: newChatUserService,
		validate:        validate,
	}
}

func (h *Handler) GetChatUsers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requesterID := auth.GetUserID(ctx)

	chatID, err := uuid.Parse(r.PathValue("chatId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: chat ID format", errs.ErrInvalidRequest))
		return
	}

	chatUsers, err := h.chatUserService.GetChatUsers(ctx, chatID, requesterID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	userIDs := make([]uuid.UUID, 0, len(chatUsers))
	for _, chatUser := range chatUsers {
		userIDs = append(userIDs, chatUser.ID)
	}

	infos, err := h.chatUserService.GetUserInfos(ctx, userIDs)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	resp := dto.GetChatUsersResponse{
		ChatUsers: make([]dto.GetChatUserResponse, 0, len(chatUsers)),
	}

	for _, chatUser := range chatUsers {
		info := infos[chatUser.ID]
		resp.ChatUsers = append(resp.ChatUsers, dto.GetChatUserResponse{
			ID:       chatUser.ID,
			ChatID:   chatUser.ChatID,
			Login:    info.Login,
			Nickname: info.DisplayName(),
			UserName: info.DisplayName(),
			Role:     string(chatUser.Role),
		})
	}

	handler.WriteJSON(ctx, w, http.StatusOK, resp)
}

func (h *Handler) AddChatUsers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requesterID := auth.GetUserID(ctx)

	chatID, err := uuid.Parse(r.PathValue("chatId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: chat ID format", errs.ErrInvalidRequest))
		return
	}

	var req dto.AddChatUsersRequest
	if err := handler.BindJSON(w, r, &req, h.validate); err != nil {
		handler.WriteError(ctx, w, handler.HandleValidationErr(err))
		return
	}

	err = h.chatUserService.AddChatUsers(ctx, chatID, req.UserNames, requesterID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

}

func (h *Handler) UpdateChatUserRole(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requesterID := auth.GetUserID(ctx)

	chatID, err := uuid.Parse(r.PathValue("chatId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: chat ID format", errs.ErrInvalidRequest))
		return
	}

	userID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: user ID format", errs.ErrInvalidRequest))
		return
	}

	var req dto.UpdateChatUserRoleRequest
	if err := handler.BindJSON(w, r, &req, h.validate); err != nil {
		handler.WriteError(ctx, w, handler.HandleValidationErr(err))
		return
	}

	err = h.chatUserService.UpdateChatUserRole(ctx, chatID, userID, req.Role, requesterID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

}

func (h *Handler) DeleteChatUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requesterID := auth.GetUserID(ctx)

	chatID, err := uuid.Parse(r.PathValue("chatId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: chat ID format", errs.ErrInvalidRequest))
		return
	}

	userID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: user ID format", errs.ErrInvalidRequest))
		return
	}

	err = h.chatUserService.DeleteChatUser(ctx, chatID, userID, requesterID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

}
