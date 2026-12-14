package dto

import (
	"time"
	"uuid"
)

type GetMessageResponse struct {
	ID            uuid.UUID               `json:"id"`
	UserID        uuid.UUID               `json:"user_id"`
	UserName      string                  `json:"user_name"`
	ChatID        uuid.UUID               `json:"chat_id"`
	Text          string                  `json:"text"`
	CreatedAt     time.Time               `json:"created_at"`
	ReplyTo       *ReplyToMessageResponse `json:"reply_to,omitempty"`
	ForwardedFrom *ForwardedFromResponse  `json:"forwarded_from,omitempty"`
	Attachments   []AttachmentResponse    `json:"attachments"`
}

type AttachmentResponse struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	FileName    string    `json:"file_name"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	URL         string    `json:"url"`
	ThumbURL    string    `json:"thumb_url"`
}

type ReplyToMessageResponse struct {
	ID       uuid.UUID `json:"id"`
	UserID   uuid.UUID `json:"user_id"`
	UserName string    `json:"user_name"`
	Text     string    `json:"text"`
}

type ForwardedFromResponse struct {
	UserID   uuid.UUID `json:"user_id"`
	UserName string    `json:"user_name"`
}

type GetMessagesResponse struct {
	Messages []GetMessageResponse `json:"messages"`
}

type CreateMessageRequest struct {
	Text             string      `json:"text" validate:"max=4096"`
	AttachmentIDs    []uuid.UUID `json:"attachment_ids" validate:"max=5"`
	ReplyToMessageID *uuid.UUID  `json:"reply_to_message_id,omitempty"`
}

type ForwardMessageRequest struct {
	MessageID *uuid.UUID `json:"message_id" validate:"required"`
}

type UpdateMessageRequest struct {
	Text string `json:"text" validate:"max=4096"`
}
