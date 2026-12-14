package testutil

import (
	"time"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/domain/model"
)

var FixtureTime = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

func NewChatUser(id, chatID uuid.UUID, role model.Role) model.ChatUser {
	return model.ChatUser{ID: id, ChatID: chatID, Role: role}
}

func NewChat(id uuid.UUID, name string, isGroup bool) model.Chat {
	return model.Chat{
		ID:            id,
		Name:          name,
		IsGroup:       isGroup,
		LastMessageAt: FixtureTime,
	}
}

func NewMessage(id, userID, chatID uuid.UUID, text string) model.Message {
	return model.Message{
		ID:        id,
		UserID:    userID,
		ChatID:    chatID,
		Text:      text,
		CreatedAt: FixtureTime,
	}
}

func NewEvent(eventType event.EventType, chatID uuid.UUID, payload any) event.Event {
	return event.Event{
		Type:    eventType,
		ChatID:  chatID,
		Payload: payload,
	}
}
