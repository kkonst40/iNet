package dto

import (
	"time"
	"uuid"
)

type GetChatResponse struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	IsGroup        bool       `json:"is_group"`
	LastMessageAt  time.Time  `json:"last_message_at"`
	InterlocutorID *uuid.UUID `json:"interlocutor_id,omitempty"`
}

type GetChatsResponse struct {
	Chats []GetChatResponse `json:"chats"`
}

type CreateGroupChatRequest struct {
	Name      string   `json:"name" validate:"nonblank"`
	UserNames []string `json:"user_names" validate:"required,dive,nonblank"`
}

type CreatePersonalChatRequest struct {
	UserName string `json:"user_name" validate:"nonblank"`
}

type UpdateChatNameRequest struct {
	Name string `json:"name" validate:"nonblank"`
}
