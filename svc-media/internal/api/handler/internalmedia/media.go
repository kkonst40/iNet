package internalmedia

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"uuid"

	"github.com/kkonst40/svc-media/internal/api/dto"
	"github.com/kkonst40/svc-media/internal/api/handler"
	errs "github.com/kkonst40/svc-media/internal/domain/errors"
	"github.com/kkonst40/svc-media/internal/domain/model"
)

const maxBatchIDs = 200

type Service interface {
	Attach(
		ctx context.Context,
		mediaIDs []uuid.UUID,
		ownerID uuid.UUID,
		resourceType string,
		resourceID uuid.UUID,
	) ([]model.Asset, error)
	Link(
		ctx context.Context,
		mediaIDs []uuid.UUID,
		resourceType string,
		resourceID uuid.UUID,
	) ([]model.Asset, error)
	Detach(ctx context.Context, resourceType string, resourceID uuid.UUID) error
	GetMany(ctx context.Context, mediaIDs []uuid.UUID) ([]model.Asset, error)
	Open(ctx context.Context, mediaID uuid.UUID, variant string) (model.Content, error)
	PublicURL(asset model.Asset) string
	ThumbURL(asset model.Asset) string
}

type Handler struct {
	service Service
}

func New(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Attach(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req dto.AttachRequest
	if err := handler.DecodeJSON(w, r, &req); err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	assets, err := h.service.Attach(
		ctx,
		req.MediaIDs,
		req.OwnerID,
		req.ResourceType,
		req.ResourceID,
	)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	response := dto.AssetsResponse{Assets: make([]dto.AssetResponse, 0, len(assets))}
	for _, asset := range assets {
		response.Assets = append(response.Assets, h.assetToDTO(asset))
	}

	handler.WriteJSON(ctx, w, http.StatusOK, response)
}

func (h *Handler) Link(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req dto.LinkRequest
	if err := handler.DecodeJSON(w, r, &req); err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	assets, err := h.service.Link(ctx, req.MediaIDs, req.ResourceType, req.ResourceID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	response := dto.AssetsResponse{Assets: make([]dto.AssetResponse, 0, len(assets))}
	for _, asset := range assets {
		response.Assets = append(response.Assets, h.assetToDTO(asset))
	}

	handler.WriteJSON(ctx, w, http.StatusOK, response)
}

func (h *Handler) Detach(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req dto.DetachRequest
	if err := handler.DecodeJSON(w, r, &req); err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	if err := h.service.Detach(ctx, req.ResourceType, req.ResourceID); err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Batch(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	mediaIDs, err := parseIDs(r)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	assets, err := h.service.GetMany(ctx, mediaIDs)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	response := dto.AssetsResponse{Assets: make([]dto.AssetResponse, 0, len(assets))}
	for _, asset := range assets {
		response.Assets = append(response.Assets, h.assetToDTO(asset))
	}

	handler.WriteJSON(ctx, w, http.StatusOK, response)
}

func (h *Handler) Content(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	mediaID, err := uuid.Parse(r.PathValue("mediaId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: media ID format", errs.ErrInvalidRequest))
		return
	}

	variant := strings.TrimSpace(r.URL.Query().Get("variant"))
	content, err := h.service.Open(ctx, mediaID, variant)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}
	defer func() {
		_ = content.Reader.Close()
	}()

	w.Header().Set("Content-Type", content.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", contentDisposition(content))
	if content.SizeBytes > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(content.SizeBytes, 10))
	}
	if content.Private {
		w.Header().Set("Cache-Control", "private, max-age=300")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}

	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, content.Reader); err != nil {
		slog.WarnContext(ctx, "media_stream_failed", "media_id", mediaID, "error", err)
	}
}

func (h *Handler) assetToDTO(asset model.Asset) dto.AssetResponse {
	return handler.AssetToDTO(
		asset,
		h.service.PublicURL(asset),
		h.service.ThumbURL(asset),
	)
}

func contentDisposition(content model.Content) string {
	if !content.Kind.IsDocument() {
		return "inline"
	}

	fileName := content.FileName
	if fileName == "" {
		fileName = "file"
	}

	value := mime.FormatMediaType("attachment", map[string]string{"filename": fileName})
	if value == "" {
		return "attachment"
	}

	return value
}

func parseIDs(r *http.Request) ([]uuid.UUID, error) {
	rawValues := r.URL.Query()["ids"]
	if len(rawValues) == 0 {
		return nil, fmt.Errorf("%w: query parameter 'ids' is required", errs.ErrInvalidRequest)
	}

	ids := make([]uuid.UUID, 0, len(rawValues))
	seen := make(map[uuid.UUID]struct{}, len(rawValues))

	for _, rawValue := range rawValues {
		for _, part := range strings.Split(rawValue, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}

			mediaID, err := uuid.Parse(part)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid media ID %q", errs.ErrInvalidRequest, part)
			}
			if _, ok := seen[mediaID]; ok {
				continue
			}

			seen[mediaID] = struct{}{}
			ids = append(ids, mediaID)
		}
	}

	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: query parameter 'ids' is empty", errs.ErrInvalidRequest)
	}
	if len(ids) > maxBatchIDs {
		return nil, fmt.Errorf("%w: at most %d ids are allowed", errs.ErrInvalidRequest, maxBatchIDs)
	}

	return ids, nil
}
