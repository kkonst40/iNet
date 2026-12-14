package model

import (
	"io"
	"time"
	"uuid"
)

type Purpose string

const (
	PurposePost Purpose = "post"
	PurposeChat Purpose = "chat"
)

func (p Purpose) Valid() bool {
	return p == PurposePost || p == PurposeChat
}

func (p Purpose) Visibility() Visibility {
	if p == PurposeChat {
		return VisibilityPrivate
	}

	return VisibilityPublic
}

type Visibility string

const (
	VisibilityPublic  Visibility = "public"
	VisibilityPrivate Visibility = "private"
)

type Kind string

const (
	KindImage    Kind = "image"
	KindDocument Kind = "document"
)

func (k Kind) IsImage() bool {
	return k == KindImage
}

func (k Kind) IsDocument() bool {
	return k == KindDocument
}

type Status string

const (
	StatusPending  Status = "pending"
	StatusAttached Status = "attached"
	StatusDeleting Status = "deleting"
)

type Asset struct {
	ID               uuid.UUID
	OwnerID          uuid.UUID
	Purpose          Purpose
	Visibility       Visibility
	Kind             Kind
	FileName         string
	Bucket           string
	ObjectKey        string
	ThumbKey         string
	ContentType      string
	SizeBytes        int64
	ThumbContentType string
	ThumbSizeBytes   int64
	Width            int
	Height           int
	Status           Status
	CreatedAt        time.Time
	ExpiresAt        *time.Time
}

func (a Asset) IsPublic() bool {
	return a.Visibility == VisibilityPublic
}

type Link struct {
	MediaID      uuid.UUID
	ResourceType string
	ResourceID   uuid.UUID
	CreatedAt    time.Time
}

type Content struct {
	Reader      io.ReadCloser
	ContentType string
	SizeBytes   int64
	Private     bool
	Kind        Kind
	FileName    string
}
