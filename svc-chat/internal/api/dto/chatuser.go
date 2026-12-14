package dto

import (
	"uuid"

	"github.com/kkonst40/svc-chat/internal/domain/model"
)

type GetChatUserResponse struct {
	ID       uuid.UUID `json:"id"`
	ChatID   uuid.UUID `json:"chat_id"`
	Login    string    `json:"login"`
	Nickname string    `json:"nickname"`
	UserName string    `json:"user_name"`
	Role     string    `json:"role"`
}

type GetChatUsersResponse struct {
	ChatUsers []GetChatUserResponse `json:"users"`
}

type UpdateChatUserRoleRequest struct {
	Role model.Role `json:"role" validate:"required,oneof=common admin owner"`
}

type AddChatUsersRequest struct {
	UserNames []string `json:"user_names" validate:"required,dive,nonblank"`
}
