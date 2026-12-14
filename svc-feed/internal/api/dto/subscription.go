package dto

import "uuid"

type UserResponse struct {
	ID       uuid.UUID `json:"id"`
	Login    string    `json:"login"`
	Nickname string    `json:"nickname"`
}

type UsersResponse struct {
	Users      []UserResponse `json:"users"`
	NextCursor *uuid.UUID     `json:"next_cursor,omitempty"`
}
