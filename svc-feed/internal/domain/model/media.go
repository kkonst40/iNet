package model

import "uuid"

// MediaAsset is the subset of media metadata needed by the feed service.
type MediaAsset struct {
	ID          uuid.UUID
	Width       int
	Height      int
	ContentType string
	Size        int64
	URL         string
	ThumbURL    string
}

type PostPhoto struct {
	MediaID  uuid.UUID
	Position int
	URL      string
	ThumbURL string
	Width    int
	Height   int
}
