package like

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	errs "github.com/kkonst40/svc-feed/internal/domain/errors"
	"github.com/kkonst40/svc-feed/internal/observability/audit"
	"github.com/kkonst40/svc-feed/internal/observability/metrics"
	"github.com/kkonst40/svc-feed/internal/repository"
)

type Repository interface {
	Add(ctx context.Context, postID, userID uuid.UUID) (int, error)
	Remove(ctx context.Context, postID, userID uuid.UUID) (int, error)
}

type Service struct {
	repository Repository
}

func New(repository Repository) *Service {
	return &Service{repository: repository}
}

func (s *Service) Like(ctx context.Context, postID, userID uuid.UUID) (int, error) {
	count, err := s.repository.Add(ctx, postID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return 0, fmt.Errorf("%w: id %v", errs.ErrPostNotFound, postID)
		}
		return 0, fmt.Errorf("like post %v: %w", postID, err)
	}
	slog.DebugContext(ctx, "post_liked", "post_id", postID, "user_id", userID)
	metrics.IncFeedLike("like")

	audit.Success(
		ctx,
		"post.liked",
		slog.Any("actor_id", userID),
		slog.Any("post_id", postID),
	)

	return count, nil
}

func (s *Service) Unlike(ctx context.Context, postID, userID uuid.UUID) (int, error) {
	count, err := s.repository.Remove(ctx, postID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return 0, fmt.Errorf("%w: id %v", errs.ErrPostNotFound, postID)
		}
		return 0, fmt.Errorf("unlike post %v: %w", postID, err)
	}
	slog.DebugContext(ctx, "post_unliked", "post_id", postID, "user_id", userID)
	metrics.IncFeedLike("unlike")

	audit.Success(
		ctx,
		"post.unliked",
		slog.Any("actor_id", userID),
		slog.Any("post_id", postID),
	)

	return count, nil
}
