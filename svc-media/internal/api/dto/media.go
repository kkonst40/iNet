package dto

import (
	"uuid"
)

type AssetResponse struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	FileName    string    `json:"file_name"`
	Width       int       `json:"width"`
	Height      int       `json:"height"`
	ContentType string    `json:"content_type"`
	Size        int64     `json:"size"`
	URL         string    `json:"url,omitempty"`
	ThumbURL    string    `json:"thumb_url,omitempty"`
}

type AssetsResponse struct {
	Assets []AssetResponse `json:"assets"`
}

type AttachRequest struct {
	MediaIDs     []uuid.UUID `json:"media_ids"`
	OwnerID      uuid.UUID   `json:"owner_id"`
	ResourceType string      `json:"resource_type"`
	ResourceID   uuid.UUID   `json:"resource_id"`
}

type DetachRequest struct {
	ResourceType string    `json:"resource_type"`
	ResourceID   uuid.UUID `json:"resource_id"`
}

type LinkRequest struct {
	MediaIDs     []uuid.UUID `json:"media_ids"`
	ResourceType string      `json:"resource_type"`
	ResourceID   uuid.UUID   `json:"resource_id"`
}
