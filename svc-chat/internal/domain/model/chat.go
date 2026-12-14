package model

import (
	"time"
	"uuid"
)

type Chat struct {
	ID             uuid.UUID
	Name           string
	IsGroup        bool
	LastMessageAt  time.Time
	InterlocutorID *uuid.UUID
}

type ChatMediaLink struct {
	MessageID uuid.UUID
	MediaID   uuid.UUID
}

type ChatFilter string

const (
	AllChats      ChatFilter = "all"
	PersonalChats ChatFilter = "personal"
	GroupChats    ChatFilter = "group"
)
