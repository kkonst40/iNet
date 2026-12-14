package feed

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/kkonst40/svc-feed/internal/api/dto"
	"github.com/kkonst40/svc-feed/internal/api/handler"
	errs "github.com/kkonst40/svc-feed/internal/domain/errors"
	"github.com/kkonst40/svc-feed/internal/domain/model"
	"github.com/kkonst40/svc-feed/internal/service/auth"
)

type Handler struct {
	feedService FeedService
}

type FeedService interface {
	GetFeed(ctx context.Context, viewerID, from uuid.UUID, count int) ([]model.Post, *uuid.UUID, error)
}

func New(feedService FeedService) *Handler {
	return &Handler{feedService: feedService}
}

func (h *Handler) GetFeed(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	viewerID := auth.GetUserID(ctx)

	from, err := handler.ParseCursor(r, "from")
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: cursor format", errs.ErrInvalidRequest))
		return
	}

	posts, nextCursor, err := h.feedService.GetFeed(ctx, viewerID, from, handler.ParsePageSize(r))
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, dto.PostsResponse{
		Posts:      handler.PostsToDTO(posts),
		NextCursor: nextCursor,
	})
}
