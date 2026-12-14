package dto

import (
	"time"
	"uuid"
)

type CreatePostRequest struct {
	Text     string      `json:"text" validate:"max=5000"`
	PhotoIDs []uuid.UUID `json:"photo_ids" validate:"max=10"`
}

type PostResponse struct {
	ID             uuid.UUID           `json:"id"`
	AuthorID       uuid.UUID           `json:"author_id"`
	AuthorLogin    string              `json:"author_login"`
	AuthorNickname string              `json:"author_nickname"`
	Text           string              `json:"text"`
	CreatedAt      time.Time           `json:"created_at"`
	LikesCount     int                 `json:"likes_count"`
	CommentsCount  int                 `json:"comments_count"`
	LikedByMe      bool                `json:"liked_by_me"`
	Photos         []PostPhotoResponse `json:"photos"`
}

type PostPhotoResponse struct {
	ID       uuid.UUID `json:"id"`
	URL      string    `json:"url"`
	ThumbURL string    `json:"thumb_url"`
	Width    int       `json:"width"`
	Height   int       `json:"height"`
	Position int       `json:"position"`
}

type PostsResponse struct {
	Posts      []PostResponse `json:"posts"`
	NextCursor *uuid.UUID     `json:"next_cursor,omitempty"`
}
