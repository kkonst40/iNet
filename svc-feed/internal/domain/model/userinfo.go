package model

import "uuid"

type UserInfo struct {
	ID        uuid.UUID
	Login     string
	Nickname  string
	AvatarURL string
	Revision  int64
}

// DisplayName returns the nickname, falling back to the login.
func (u UserInfo) DisplayName() string {
	if u.Nickname != "" {
		return u.Nickname
	}

	return u.Login
}
