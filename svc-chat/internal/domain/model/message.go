package model

import (
	"time"
	"uuid"
)

type Message struct {
	ID               uuid.UUID
	UserID           uuid.UUID
	UserName         string
	ChatID           uuid.UUID
	Text             string
	CreatedAt        time.Time
	ReplyToMessageID *uuid.UUID
	ReplyTo          *MessagePreview
	ForwardedFrom    *ForwardedFrom
	Attachments      []Attachment
}

type Attachment struct {
	ID          uuid.UUID
	Kind        string
	FileName    string
	Width       int
	Height      int
	ContentType string
	SizeBytes   int64
}

func (a Attachment) IsImage() bool {
	return a.Kind == "image"
}

type MessagePreview struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	UserName string
	Text     string
}

type ForwardedFrom struct {
	UserID   uuid.UUID
	UserName string
}
