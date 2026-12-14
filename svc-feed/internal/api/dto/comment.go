package dto

import (
	"time"
	"uuid"
)

type CreateCommentRequest struct {
	Text            string     `json:"text" validate:"nonblank,max=2000"`
	ParentCommentID *uuid.UUID `json:"parent_comment_id,omitempty"`
}

type CommentResponse struct {
	ID              uuid.UUID         `json:"id"`
	PostID          uuid.UUID         `json:"post_id"`
	AuthorID        uuid.UUID         `json:"author_id"`
	AuthorLogin     string            `json:"author_login"`
	AuthorNickname  string            `json:"author_nickname"`
	ParentCommentID *uuid.UUID        `json:"parent_comment_id,omitempty"`
	Text            string            `json:"text"`
	CreatedAt       time.Time         `json:"created_at"`
	Replies         []CommentResponse `json:"replies,omitempty"`
}

type CommentsResponse struct {
	Comments   []CommentResponse `json:"comments"`
	NextCursor *uuid.UUID        `json:"next_cursor,omitempty"`
}
