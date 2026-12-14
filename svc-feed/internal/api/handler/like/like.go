package like

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/kkonst40/svc-feed/internal/api/dto"
	"github.com/kkonst40/svc-feed/internal/api/handler"
	errs "github.com/kkonst40/svc-feed/internal/domain/errors"
	"github.com/kkonst40/svc-feed/internal/service/auth"
)

type Handler struct {
	likeService LikeService
}

type LikeService interface {
	Like(ctx context.Context, postID, userID uuid.UUID) (int, error)
	Unlike(ctx context.Context, postID, userID uuid.UUID) (int, error)
}

func New(likeService LikeService) *Handler {
	return &Handler{likeService: likeService}
}

func (h *Handler) Like(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := auth.GetUserID(ctx)

	postID, err := uuid.Parse(r.PathValue("postId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: post ID format", errs.ErrInvalidRequest))
		return
	}

	count, err := h.likeService.Like(ctx, postID, userID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, dto.LikeResponse{
		LikesCount: count,
		LikedByMe:  true,
	})
}

func (h *Handler) Unlike(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := auth.GetUserID(ctx)

	postID, err := uuid.Parse(r.PathValue("postId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: post ID format", errs.ErrInvalidRequest))
		return
	}

	count, err := h.likeService.Unlike(ctx, postID, userID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, dto.LikeResponse{
		LikesCount: count,
		LikedByMe:  false,
	})
}
