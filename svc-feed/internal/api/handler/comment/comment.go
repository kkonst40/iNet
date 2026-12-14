package comment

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
	commentService CommentService
	validate       *handler.RequestValidator
}

type CommentService interface {
	Create(
		ctx context.Context,
		postID, authorID uuid.UUID,
		text string,
		parentCommentID *uuid.UUID,
	) (model.Comment, error)
	GetTree(
		ctx context.Context,
		postID, viewerID, from uuid.UUID,
		count int,
	) ([]*model.Comment, *uuid.UUID, error)
	Delete(ctx context.Context, commentID, requesterID uuid.UUID) error
}

func New(commentService CommentService, validate *handler.RequestValidator) *Handler {
	return &Handler{
		commentService: commentService,
		validate:       validate,
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	authorID := auth.GetUserID(ctx)

	postID, err := uuid.Parse(r.PathValue("postId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: post ID format", errs.ErrInvalidRequest))
		return
	}

	var req dto.CreateCommentRequest
	if err := handler.BindJSON(w, r, &req, h.validate); err != nil {
		handler.WriteError(ctx, w, handler.HandleValidationErr(err))
		return
	}

	comment, err := h.commentService.Create(
		ctx,
		postID,
		authorID,
		req.Text,
		req.ParentCommentID,
	)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	w.Header().Set("Location", fmt.Sprintf("/comments/%s", comment.ID))
	w.WriteHeader(http.StatusCreated)
}

func (h *Handler) GetTree(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	viewerID := auth.GetUserID(ctx)

	postID, err := uuid.Parse(r.PathValue("postId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: post ID format", errs.ErrInvalidRequest))
		return
	}

	from, err := handler.ParseCursor(r, "from")
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: cursor format", errs.ErrInvalidRequest))
		return
	}

	roots, nextCursor, err := h.commentService.GetTree(
		ctx,
		postID,
		viewerID,
		from,
		handler.ParsePageSize(r),
	)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	resp := dto.CommentsResponse{
		Comments:   make([]dto.CommentResponse, 0, len(roots)),
		NextCursor: nextCursor,
	}
	for _, root := range roots {
		resp.Comments = append(resp.Comments, commentToDTO(root))
	}

	handler.WriteJSON(ctx, w, http.StatusOK, resp)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requesterID := auth.GetUserID(ctx)

	commentID, err := uuid.Parse(r.PathValue("commentId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: comment ID format", errs.ErrInvalidRequest))
		return
	}

	if err := h.commentService.Delete(ctx, commentID, requesterID); err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func commentToDTO(comment *model.Comment) dto.CommentResponse {
	resp := dto.CommentResponse{
		ID:              comment.ID,
		PostID:          comment.PostID,
		AuthorID:        comment.AuthorID,
		AuthorLogin:     comment.AuthorLogin,
		AuthorNickname:  comment.AuthorNickname,
		ParentCommentID: comment.ParentCommentID,
		Text:            comment.Text,
		CreatedAt:       comment.CreatedAt,
	}

	if len(comment.Replies) > 0 {
		resp.Replies = make([]dto.CommentResponse, 0, len(comment.Replies))
		for _, reply := range comment.Replies {
			resp.Replies = append(resp.Replies, commentToDTO(reply))
		}
	}

	return resp
}
