package media

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/api/handler"
	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/service/auth"
)

type Service interface {
	GetContent(
		ctx context.Context,
		mediaID uuid.UUID,
		userID uuid.UUID,
		variant string,
	) (model.MediaContent, error)
}

type Handler struct {
	service Service
}

func New(service Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	mediaID, err := uuid.Parse(r.PathValue("mediaId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: media ID format", errs.ErrInvalidRequest))
		return
	}

	content, err := h.service.GetContent(
		ctx,
		mediaID,
		auth.GetUserID(ctx),
		r.URL.Query().Get("variant"),
	)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}
	defer func() {
		_ = content.Reader.Close()
	}()

	w.Header().Set("Content-Type", content.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	disposition := content.ContentDisposition
	if disposition == "" {
		disposition = "inline"
	}
	w.Header().Set("Content-Disposition", disposition)
	w.Header().Set("Cache-Control", "private, max-age=300")
	if content.SizeBytes > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(content.SizeBytes, 10))
	}

	w.WriteHeader(http.StatusOK)
	if _, err := io.Copy(w, content.Reader); err != nil {
		slog.WarnContext(ctx, "chat_media_stream_failed", "media_id", mediaID, "error", err)
	}
}
