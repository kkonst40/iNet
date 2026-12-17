package comment

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-feed/internal/domain/errors"
	"github.com/kkonst40/svc-feed/internal/domain/model"
	"github.com/kkonst40/svc-feed/internal/observability/audit"
	"github.com/kkonst40/svc-feed/internal/observability/metrics"
	"github.com/kkonst40/svc-feed/internal/repository"
)

type Repository interface {
	Create(ctx context.Context, comment *model.Comment) error
	Get(ctx context.Context, commentID uuid.UUID) (model.Comment, error)
	GetTree(ctx context.Context, postID, from uuid.UUID, count int) ([]model.Comment, error)
	DeleteSubtree(ctx context.Context, commentID, postID uuid.UUID) (int64, error)
}

type PostRepository interface {
	Get(ctx context.Context, postID, viewerID uuid.UUID) (model.Post, error)
}

type UserResolver interface {
	GetUserInfos(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]model.UserInfo, error)
}

type Service struct {
	repository Repository
	posts      PostRepository
	users      UserResolver
}

func New(repository Repository, posts PostRepository, users UserResolver) *Service {
	return &Service{
		repository: repository,
		posts:      posts,
		users:      users,
	}
}

func (s *Service) Create(
	ctx context.Context,
	postID uuid.UUID,
	authorID uuid.UUID,
	text string,
	parentCommentID *uuid.UUID,
) (model.Comment, error) {
	if _, err := s.posts.Get(ctx, postID, authorID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Comment{}, fmt.Errorf("%w: id %v", errs.ErrPostNotFound, postID)
		}
		return model.Comment{}, fmt.Errorf("get post %v before comment: %w", postID, err)
	}

	if parentCommentID != nil {
		parent, err := s.repository.Get(ctx, *parentCommentID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return model.Comment{}, fmt.Errorf(
					"%w: parent comment %v not found",
					errs.ErrInvalidRequest,
					*parentCommentID,
				)
			}
			return model.Comment{}, fmt.Errorf("get parent comment %v: %w", *parentCommentID, err)
		}

		if parent.PostID != postID {
			return model.Comment{}, fmt.Errorf(
				"%w: parent comment belongs to another post",
				errs.ErrInvalidRequest,
			)
		}
	}

	comment := model.Comment{
		ID:              uuid.NewV7(),
		PostID:          postID,
		AuthorID:        authorID,
		ParentCommentID: parentCommentID,
		Text:            text,
		CreatedAt:       time.Now(),
	}

	if err := s.repository.Create(ctx, &comment); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Comment{}, fmt.Errorf("%w: id %v", errs.ErrPostNotFound, postID)
		}
		return model.Comment{}, fmt.Errorf("create comment: %w", err)
	}
	slog.DebugContext(ctx, "comment_created", "comment_id", comment.ID, "post_id", postID)
	metrics.IncFeedCommentCreated()

	audit.Success(
		ctx,
		"comment.created",
		slog.Any("actor_id", authorID),
		slog.Any("post_id", postID),
		slog.Any("comment_id", comment.ID),
	)

	return comment, nil
}

func (s *Service) GetTree(
	ctx context.Context,
	postID uuid.UUID,
	viewerID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]*model.Comment, *uuid.UUID, error) {
	if _, err := s.posts.Get(ctx, postID, viewerID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, nil, fmt.Errorf("%w: id %v", errs.ErrPostNotFound, postID)
		}
		return nil, nil, fmt.Errorf("get post %v before comments: %w", postID, err)
	}

	flat, err := s.repository.GetTree(ctx, postID, from, count)
	if err != nil {
		return nil, nil, fmt.Errorf("get comments of post %v: %w", postID, err)
	}

	authorIDs := make([]uuid.UUID, 0, len(flat))
	for _, comment := range flat {
		authorIDs = append(authorIDs, comment.AuthorID)
	}

	infos, err := s.users.GetUserInfos(ctx, authorIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve comment authors: %w", err)
	}

	for i := range flat {
		info := infos[flat[i].AuthorID]
		flat[i].AuthorLogin = info.Login
		flat[i].AuthorNickname = info.DisplayName()
	}

	roots := buildTree(flat)

	return roots, nextCursor(roots, count), nil
}

func (s *Service) Delete(ctx context.Context, commentID, requesterID uuid.UUID) error {
	comment, err := s.repository.Get(ctx, commentID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: id %v", errs.ErrCommentNotFound, commentID)
		}
		return fmt.Errorf("get comment %v: %w", commentID, err)
	}

	if comment.AuthorID != requesterID {
		return fmt.Errorf(
			"%w: user %v does not own comment %v",
			errs.ErrForbidden,
			requesterID,
			commentID,
		)
	}

	deletedCount, err := s.repository.DeleteSubtree(ctx, commentID, comment.PostID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: id %v", errs.ErrCommentNotFound, commentID)
		}
		return fmt.Errorf("delete comment %v: %w", commentID, err)
	}
	slog.DebugContext(
		ctx,
		"comment_deleted",
		"comment_id", commentID,
		"deleted_count", deletedCount,
	)

	audit.Success(
		ctx,
		"comment.deleted",
		slog.Any("actor_id", requesterID),
		slog.Any("post_id", comment.PostID),
		slog.Any("comment_id", commentID),
		slog.Int64("deleted_count", deletedCount),
	)

	return nil
}

func buildTree(flat []model.Comment) []*model.Comment {
	if len(flat) == 0 {
		return nil
	}

	nodes := make(map[uuid.UUID]*model.Comment, len(flat))
	for i := range flat {
		comment := flat[i]
		comment.Replies = nil
		nodes[comment.ID] = &comment
	}

	roots := make([]*model.Comment, 0)
	for i := range flat {
		comment := nodes[flat[i].ID]

		if comment.ParentCommentID == nil {
			roots = append(roots, comment)
			continue
		}

		parent, ok := nodes[*comment.ParentCommentID]
		if !ok {
			// Should not happen: the recursive query returns whole subtrees.
			roots = append(roots, comment)
			continue
		}

		parent.Replies = append(parent.Replies, comment)
	}

	slices.SortFunc(roots, func(a, b *model.Comment) int {
		return b.ID.Compare(a.ID)
	})

	return roots
}

func nextCursor(roots []*model.Comment, count int) *uuid.UUID {
	if len(roots) == 0 || len(roots) < count {
		return nil
	}

	cursor := roots[len(roots)-1].ID

	return &cursor
}
