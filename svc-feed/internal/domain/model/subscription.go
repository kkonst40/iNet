package model

import (
	"time"
	"uuid"
)

type Subscription struct {
	ID         uuid.UUID
	FollowerID uuid.UUID
	FolloweeID uuid.UUID
	CreatedAt  time.Time
}

type UserSummary struct {
	ID       uuid.UUID
	Login    string
	Nickname string
}

type UserProfile struct {
	ID             uuid.UUID
	Login          string
	Nickname       string
	PostsCount     int
	FollowersCount int
	FollowingCount int
	IsFollowing    bool
	IsMe           bool
}
