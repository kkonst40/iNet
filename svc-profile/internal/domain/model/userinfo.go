package model

import "uuid"

// UserInfo is the public identity of a user resolved by svc-profile.
type UserInfo struct {
	ID           uuid.UUID
	Login        string
	Nickname     string
	AvatarURL    string
	Revision     int64
	LoginVersion int64
}
