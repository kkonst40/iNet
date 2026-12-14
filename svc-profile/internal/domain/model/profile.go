package model

import (
	"time"
	"uuid"
)

// Profile is the svc-profile view of a user. Login is a synchronized copy
// of the SSO login; the rest of the fields are owned by this service.
type Profile struct {
	UserID             uuid.UUID
	Login              string
	Nickname           string
	Bio                *string
	BirthDate          *time.Time
	PhotoKey           *string
	PhotoThumbKey      *string
	PhotoURL           string
	AvatarURL          string
	Revision           int64
	SourceLoginVersion int64
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// PhotoBackfillItem is a profile that still needs a generated avatar.
type PhotoBackfillItem struct {
	UserID   uuid.UUID
	PhotoKey string
}

// Avatar is the avatar URL lookup result for a user. AvatarURL is empty when
// the user has no profile photo or no generated avatar.
type Avatar struct {
	UserID    uuid.UUID
	AvatarURL string
}
