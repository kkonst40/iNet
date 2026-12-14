package dto

import (
	"time"
	"uuid"
)

// UpdateProfileRequest is a full replacement of the editable profile fields.
// Omitted or null bio/birth_date clear the corresponding value.
type UpdateProfileRequest struct {
	Nickname  string `json:"nickname" validate:"required,nonblank,max=128"`
	Bio       string `json:"bio" validate:"max=2000"`
	BirthDate string `json:"birth_date" validate:"omitempty,birthdate"`
}

type ProfileResponse struct {
	ID        uuid.UUID `json:"id"`
	Login     string    `json:"login"`
	Nickname  string    `json:"nickname"`
	PhotoURL  *string   `json:"photo_url"`
	AvatarURL *string   `json:"avatar_url"`
	Bio       *string   `json:"bio"`
	BirthDate *string   `json:"birth_date"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AvatarResponse struct {
	UserID    uuid.UUID `json:"user_id"`
	AvatarURL *string   `json:"avatar_url"`
}

type AvatarsResponse struct {
	Avatars []AvatarResponse `json:"avatars"`
}
