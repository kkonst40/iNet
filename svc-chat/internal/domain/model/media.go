package model

import (
	"io"
	"uuid"
)

type MediaAsset struct {
	ID          uuid.UUID
	Kind        string
	FileName    string
	Width       int
	Height      int
	ContentType string
	Size        int64
}

func (a MediaAsset) IsImage() bool {
	return a.Kind == "image"
}

type MediaContent struct {
	Reader             io.ReadCloser
	ContentType        string
	ContentDisposition string
	SizeBytes          int64
}

func (a MediaAsset) URL() string {
	return "/api/chat/media/" + a.ID.String()
}

func (a MediaAsset) ThumbURL() string {
	return a.URL() + "?variant=thumb"
}
