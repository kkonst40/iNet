package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"uuid"

	"github.com/kkonst40/svc-media/internal/api/dto"
	"github.com/kkonst40/svc-media/internal/api/handler"
	errs "github.com/kkonst40/svc-media/internal/domain/errors"
	"github.com/kkonst40/svc-media/internal/domain/model"
	"github.com/kkonst40/svc-media/internal/service/auth"
)

const multipartOverheadBytes int64 = 1 << 20

type Service interface {
	Upload(
		ctx context.Context,
		ownerID uuid.UUID,
		purpose model.Purpose,
		data []byte,
		contentType string,
		fileName string,
	) (model.Asset, error)
	DeletePending(ctx context.Context, mediaID uuid.UUID, ownerID uuid.UUID) error
	PublicURL(asset model.Asset) string
	ThumbURL(asset model.Asset) string
}

type Handler struct {
	service        Service
	maxUploadBytes int64
}

func New(service Service, maxUploadBytes int64) *Handler {
	return &Handler{
		service:        service,
		maxUploadBytes: maxUploadBytes,
	}
}

func (h *Handler) Upload(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ownerID := auth.GetUserID(ctx)

	purpose := model.Purpose(strings.TrimSpace(r.URL.Query().Get("purpose")))
	if !purpose.Valid() {
		handler.WriteError(ctx, w, fmt.Errorf("%w: purpose must be post or chat", errs.ErrInvalidRequest))
		return
	}

	maxBodyBytes := h.maxUploadBytes + multipartOverheadBytes
	if r.ContentLength > maxBodyBytes {
		handler.WriteError(ctx, w, errs.ErrTooLarge)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			handler.WriteError(ctx, w, errs.ErrTooLarge)
			return
		}
		handler.WriteError(ctx, w, fmt.Errorf("%w: invalid multipart body", errs.ErrInvalidRequest))
		return
	}
	if r.MultipartForm != nil {
		defer func() {
			_ = r.MultipartForm.RemoveAll()
		}()
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		file, header, err = r.FormFile("photo")
	}
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: multipart field 'file' is required", errs.ErrInvalidRequest))
		return
	}
	defer func() {
		_ = file.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(file, h.maxUploadBytes+1))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: read file", errs.ErrInvalidRequest))
		return
	}
	if int64(len(data)) > h.maxUploadBytes {
		handler.WriteError(ctx, w, errs.ErrTooLarge)
		return
	}
	if len(data) == 0 {
		handler.WriteError(ctx, w, fmt.Errorf("%w: file is empty", errs.ErrInvalidRequest))
		return
	}

	asset, err := h.service.Upload(
		ctx,
		ownerID,
		purpose,
		data,
		http.DetectContentType(data),
		header.Filename,
	)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	response := h.toDTO(asset)
	w.Header().Set("Location", "/api/media/uploads/"+asset.ID.String())
	handler.WriteJSON(ctx, w, http.StatusCreated, response)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ownerID := auth.GetUserID(ctx)

	mediaID, err := uuid.Parse(r.PathValue("mediaId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: media ID format", errs.ErrInvalidRequest))
		return
	}

	if err := h.service.DeletePending(ctx, mediaID, ownerID); err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) toDTO(asset model.Asset) dto.AssetResponse {
	return handler.AssetToDTO(
		asset,
		h.service.PublicURL(asset),
		h.service.ThumbURL(asset),
	)
}
