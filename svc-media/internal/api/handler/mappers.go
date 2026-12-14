package handler

import (
	"github.com/kkonst40/svc-media/internal/api/dto"
	"github.com/kkonst40/svc-media/internal/domain/model"
)

func AssetToDTO(asset model.Asset, url, thumbURL string) dto.AssetResponse {
	kind := string(asset.Kind)
	if kind == "" {
		kind = string(model.KindImage)
	}

	fileName := asset.FileName
	if fileName == "" {
		fileName = defaultFileName(asset.ContentType)
	}

	return dto.AssetResponse{
		ID:          asset.ID,
		Kind:        kind,
		FileName:    fileName,
		Width:       asset.Width,
		Height:      asset.Height,
		ContentType: asset.ContentType,
		Size:        asset.SizeBytes,
		URL:         url,
		ThumbURL:    thumbURL,
	}
}

func defaultFileName(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return "image.jpg"
	case "image/png":
		return "image.png"
	case "image/webp":
		return "image.webp"
	default:
		return "file"
	}
}
