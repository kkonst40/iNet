package post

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
	postService PostService
	validate    *handler.RequestValidator
}

type PostService interface {
	Create(
		ctx context.Context,
		authorID uuid.UUID,
		text string,
		photoIDs []uuid.UUID,
	) (model.Post, error)
	Get(ctx context.Context, postID, viewerID uuid.UUID) (model.Post, error)
	Delete(ctx context.Context, postID, requesterID uuid.UUID) error
	GetByAuthor(
		ctx context.Context,
		authorID, viewerID, from uuid.UUID,
		count int,
	) ([]model.Post, *uuid.UUID, error)
}

func New(postService PostService, validate *handler.RequestValidator) *Handler {
	return &Handler{
		postService: postService,
		validate:    validate,
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	authorID := auth.GetUserID(ctx)

	var req dto.CreatePostRequest
	if err := handler.BindJSON(w, r, &req, h.validate); err != nil {
		handler.WriteError(ctx, w, handler.HandleValidationErr(err))
		return
	}

	post, err := h.postService.Create(ctx, authorID, req.Text, req.PhotoIDs)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	w.Header().Set("Location", fmt.Sprintf("/posts/%s", post.ID))
	w.WriteHeader(http.StatusCreated)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	viewerID := auth.GetUserID(ctx)

	postID, err := uuid.Parse(r.PathValue("postId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: post ID format", errs.ErrInvalidRequest))
		return
	}

	post, err := h.postService.Get(ctx, postID, viewerID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, handler.PostToDTO(post))
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requesterID := auth.GetUserID(ctx)

	postID, err := uuid.Parse(r.PathValue("postId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: post ID format", errs.ErrInvalidRequest))
		return
	}

	if err := h.postService.Delete(ctx, postID, requesterID); err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) GetByAuthor(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	viewerID := auth.GetUserID(ctx)

	authorID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: user ID format", errs.ErrInvalidRequest))
		return
	}

	from, err := handler.ParseCursor(r, "from")
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: cursor format", errs.ErrInvalidRequest))
		return
	}

	posts, nextCursor, err := h.postService.GetByAuthor(
		ctx,
		authorID,
		viewerID,
		from,
		handler.ParsePageSize(r),
	)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, dto.PostsResponse{
		Posts:      handler.PostsToDTO(posts),
		NextCursor: nextCursor,
	})
}
