package dto

import "uuid"

type ProfileResponse struct {
	ID             uuid.UUID `json:"id"`
	Login          string    `json:"login"`
	Nickname       string    `json:"nickname"`
	PostsCount     int       `json:"posts_count"`
	FollowersCount int       `json:"followers_count"`
	FollowingCount int       `json:"following_count"`
	IsFollowing    bool      `json:"is_following"`
	IsMe           bool      `json:"is_me"`
}
