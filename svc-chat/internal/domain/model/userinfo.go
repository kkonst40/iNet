package model

import "uuid"

// UserInfo describes a user account returned by svc-profile.
type UserInfo struct {
	ID        uuid.UUID
	Login     string
	Nickname  string
	AvatarURL string
	Revision  int64
}

// DisplayName returns the nickname, falling back to the login for profiles
// that do not have a nickname yet.
func (u UserInfo) DisplayName() string {
	if u.Nickname != "" {
		return u.Nickname
	}

	return u.Login
}
