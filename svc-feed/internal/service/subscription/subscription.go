package subscription

import (
	"context"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-feed/internal/domain/errors"
	"github.com/kkonst40/svc-feed/internal/domain/model"
	"github.com/kkonst40/svc-feed/internal/observability/audit"
	"github.com/kkonst40/svc-feed/internal/observability/metrics"
)

type Repository interface {
	Follow(ctx context.Context, subscription *model.Subscription) error
	Unfollow(ctx context.Context, followerID, followeeID uuid.UUID) error
	Exists(ctx context.Context, followerID, followeeID uuid.UUID) (bool, error)
	CountFollowers(ctx context.Context, userID uuid.UUID) (int, error)
	CountFollowing(ctx context.Context, userID uuid.UUID) (int, error)
	ListFollowers(ctx context.Context, userID, from uuid.UUID, count int) ([]model.Subscription, error)
	ListFollowing(ctx context.Context, userID, from uuid.UUID, count int) ([]model.Subscription, error)
}

type UserResolver interface {
	Exist(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]struct{}, error)
	GetUserInfos(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]model.UserInfo, error)
}

type Service struct {
	repository Repository
	users      UserResolver
}

func New(repository Repository, users UserResolver) *Service {
	return &Service{
		repository: repository,
		users:      users,
	}
}

func (s *Service) Follow(ctx context.Context, followerID, followeeID uuid.UUID) error {
	if followerID == followeeID {
		return fmt.Errorf("%w: cannot subscribe to yourself", errs.ErrInvalidRequest)
	}

	existing, err := s.users.Exist(ctx, []uuid.UUID{followeeID})
	if err != nil {
		return fmt.Errorf("check user %v existence: %w", followeeID, err)
	}
	if _, ok := existing[followeeID]; !ok {
		return fmt.Errorf("%w: id %v", errs.ErrUserNotFound, followeeID)
	}

	err = s.repository.Follow(ctx, &model.Subscription{
		ID:         uuid.NewV7(),
		FollowerID: followerID,
		FolloweeID: followeeID,
		CreatedAt:  time.Now(),
	})
	if err != nil {
		return fmt.Errorf("subscribe %v to %v: %w", followerID, followeeID, err)
	}
	slog.DebugContext(ctx, "subscription_created", "follower_id", followerID, "followee_id", followeeID)
	metrics.IncFeedFollow("follow")

	audit.Success(
		ctx,
		"subscription.followed",
		slog.Any("actor_id", followerID),
		slog.Any("target_id", followeeID),
	)

	return nil
}

func (s *Service) Unfollow(ctx context.Context, followerID, followeeID uuid.UUID) error {
	if err := s.repository.Unfollow(ctx, followerID, followeeID); err != nil {
		return fmt.Errorf("unsubscribe %v from %v: %w", followerID, followeeID, err)
	}
	slog.DebugContext(ctx, "subscription_deleted", "follower_id", followerID, "followee_id", followeeID)
	metrics.IncFeedFollow("unfollow")

	audit.Success(
		ctx,
		"subscription.unfollowed",
		slog.Any("actor_id", followerID),
		slog.Any("target_id", followeeID),
	)

	return nil
}

func (s *Service) IsFollowing(ctx context.Context, followerID, followeeID uuid.UUID) (bool, error) {
	exists, err := s.repository.Exists(ctx, followerID, followeeID)
	if err != nil {
		return false, fmt.Errorf("check subscription %v -> %v: %w", followerID, followeeID, err)
	}

	return exists, nil
}

func (s *Service) Counts(ctx context.Context, userID uuid.UUID) (int, int, error) {
	followers, err := s.repository.CountFollowers(ctx, userID)
	if err != nil {
		return 0, 0, fmt.Errorf("count followers of %v: %w", userID, err)
	}

	following, err := s.repository.CountFollowing(ctx, userID)
	if err != nil {
		return 0, 0, fmt.Errorf("count following of %v: %w", userID, err)
	}

	return followers, following, nil
}

func (s *Service) ListFollowers(
	ctx context.Context,
	userID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]model.UserSummary, *uuid.UUID, error) {
	if err := s.ensureUserExists(ctx, userID); err != nil {
		return nil, nil, err
	}

	subscriptions, err := s.repository.ListFollowers(ctx, userID, from, count)
	if err != nil {
		return nil, nil, fmt.Errorf("list followers of %v: %w", userID, err)
	}

	userIDs := make([]uuid.UUID, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		userIDs = append(userIDs, subscription.FollowerID)
	}

	users, err := s.userSummaries(ctx, userIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve followers of %v: %w", userID, err)
	}

	return users, nextCursor(subscriptions, count), nil
}

func (s *Service) ListFollowing(
	ctx context.Context,
	userID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]model.UserSummary, *uuid.UUID, error) {
	if err := s.ensureUserExists(ctx, userID); err != nil {
		return nil, nil, err
	}

	subscriptions, err := s.repository.ListFollowing(ctx, userID, from, count)
	if err != nil {
		return nil, nil, fmt.Errorf("list following of %v: %w", userID, err)
	}

	userIDs := make([]uuid.UUID, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		userIDs = append(userIDs, subscription.FolloweeID)
	}

	users, err := s.userSummaries(ctx, userIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve following of %v: %w", userID, err)
	}

	return users, nextCursor(subscriptions, count), nil
}

func (s *Service) ensureUserExists(ctx context.Context, userID uuid.UUID) error {
	existing, err := s.users.Exist(ctx, []uuid.UUID{userID})
	if err != nil {
		return fmt.Errorf("check user %v existence: %w", userID, err)
	}
	if _, ok := existing[userID]; !ok {
		return fmt.Errorf("%w: id %v", errs.ErrUserNotFound, userID)
	}

	return nil
}

func (s *Service) userSummaries(
	ctx context.Context,
	userIDs []uuid.UUID,
) ([]model.UserSummary, error) {
	infos, err := s.users.GetUserInfos(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	result := make([]model.UserSummary, 0, len(userIDs))
	for _, userID := range userIDs {
		info := infos[userID]
		result = append(result, model.UserSummary{
			ID:       userID,
			Login:    info.Login,
			Nickname: info.DisplayName(),
		})
	}

	return result, nil
}

func nextCursor(subscriptions []model.Subscription, count int) *uuid.UUID {
	if len(subscriptions) == 0 || len(subscriptions) < count {
		return nil
	}

	cursor := subscriptions[len(subscriptions)-1].ID

	return &cursor
}
