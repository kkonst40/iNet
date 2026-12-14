package model

import (
	"time"
	"uuid"
)

type Post struct {
	ID             uuid.UUID
	AuthorID       uuid.UUID
	AuthorLogin    string
	AuthorNickname string
	Text           string
	CreatedAt      time.Time
	LikesCount     int
	CommentsCount  int
	LikedByMe      bool
	Photos         []PostPhoto
}
