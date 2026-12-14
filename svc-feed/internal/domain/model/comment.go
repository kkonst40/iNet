package model

import (
	"time"
	"uuid"
)

type Comment struct {
	ID              uuid.UUID
	PostID          uuid.UUID
	AuthorID        uuid.UUID
	AuthorLogin     string
	AuthorNickname  string
	ParentCommentID *uuid.UUID
	Text            string
	CreatedAt       time.Time
	Replies         []*Comment
}
