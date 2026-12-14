package profile

import (
	"context"
	"fmt"
	"uuid"

	"github.com/kkonst40/svc-feed/internal/domain/model"
)

type UserResolver interface {
	GetUserByID(ctx context.Context, userID uuid.UUID) (model.UserInfo, error)
	GetUserByLogin(ctx context.Context, login string) (model.UserInfo, error)
}

type SubscriptionRepository interface {
	CountFollowers(ctx context.Context, userID uuid.UUID) (int, error)
	CountFollowing(ctx context.Context, userID uuid.UUID) (int, error)
	Exists(ctx context.Context, followerID, followeeID uuid.UUID) (bool, error)
}

type PostRepository interface {
	CountByAuthor(ctx context.Context, authorID uuid.UUID) (int, error)
}

type Service struct {
	users         UserResolver
	subscriptions SubscriptionRepository
	posts         PostRepository
}

func New(
	users UserResolver,
	subscriptions SubscriptionRepository,
	posts PostRepository,
) *Service {
	return &Service{
		users:         users,
		subscriptions: subscriptions,
		posts:         posts,
	}
}

func (s *Service) GetByID(
	ctx context.Context,
	userID uuid.UUID,
	viewerID uuid.UUID,
) (model.UserProfile, error) {
	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		return model.UserProfile{}, fmt.Errorf("resolve user %v: %w", userID, err)
	}

	return s.buildProfile(ctx, user, viewerID)
}

func (s *Service) GetByLogin(
	ctx context.Context,
	login string,
	viewerID uuid.UUID,
) (model.UserProfile, error) {
	user, err := s.users.GetUserByLogin(ctx, login)
	if err != nil {
		return model.UserProfile{}, fmt.Errorf("resolve user %q: %w", login, err)
	}

	return s.buildProfile(ctx, user, viewerID)
}

func (s *Service) buildProfile(
	ctx context.Context,
	user model.UserInfo,
	viewerID uuid.UUID,
) (model.UserProfile, error) {
	followers, err := s.subscriptions.CountFollowers(ctx, user.ID)
	if err != nil {
		return model.UserProfile{}, fmt.Errorf("count followers of %v: %w", user.ID, err)
	}

	following, err := s.subscriptions.CountFollowing(ctx, user.ID)
	if err != nil {
		return model.UserProfile{}, fmt.Errorf("count following of %v: %w", user.ID, err)
	}

	posts, err := s.posts.CountByAuthor(ctx, user.ID)
	if err != nil {
		return model.UserProfile{}, fmt.Errorf("count posts of %v: %w", user.ID, err)
	}

	isFollowing := false
	if user.ID != viewerID {
		isFollowing, err = s.subscriptions.Exists(ctx, viewerID, user.ID)
		if err != nil {
			return model.UserProfile{}, fmt.Errorf(
				"check subscription %v -> %v: %w",
				viewerID,
				user.ID,
				err,
			)
		}
	}

	return model.UserProfile{
		ID:             user.ID,
		Login:          user.Login,
		Nickname:       user.DisplayName(),
		PostsCount:     posts,
		FollowersCount: followers,
		FollowingCount: following,
		IsFollowing:    isFollowing,
		IsMe:           user.ID == viewerID,
	}, nil
}
