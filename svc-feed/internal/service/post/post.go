package post

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-feed/internal/domain/errors"
	"github.com/kkonst40/svc-feed/internal/domain/model"
	"github.com/kkonst40/svc-feed/internal/observability/audit"
	"github.com/kkonst40/svc-feed/internal/observability/metrics"
	"github.com/kkonst40/svc-feed/internal/repository"
)

type Repository interface {
	Create(ctx context.Context, post *model.Post, photos ...model.PostPhoto) error
	Get(ctx context.Context, postID, viewerID uuid.UUID) (model.Post, error)
	Delete(ctx context.Context, postID uuid.UUID) error
	GetFeed(ctx context.Context, viewerID, from uuid.UUID, count int) ([]model.Post, error)
	GetByAuthor(ctx context.Context, authorID, viewerID, from uuid.UUID, count int) ([]model.Post, error)
	GetPhotos(ctx context.Context, postIDs []uuid.UUID) (map[uuid.UUID][]model.PostPhoto, error)
	CountByAuthor(ctx context.Context, authorID uuid.UUID) (int, error)
}

type UserResolver interface {
	GetUserInfos(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]model.UserInfo, error)
	GetUserByID(ctx context.Context, userID uuid.UUID) (model.UserInfo, error)
}

type MediaClient interface {
	Attach(
		ctx context.Context,
		mediaIDs []uuid.UUID,
		ownerID uuid.UUID,
		resourceType string,
		resourceID uuid.UUID,
	) ([]model.MediaAsset, error)
	Detach(ctx context.Context, resourceType string, resourceID uuid.UUID) error
	GetMany(ctx context.Context, mediaIDs []uuid.UUID) ([]model.MediaAsset, error)
}

const (
	maxPostPhotos     = 10
	maxPostTextLength = 5000
	resourceTypePost  = "post"
)

type Service struct {
	repository Repository
	users      UserResolver
	media      MediaClient
}

func New(repository Repository, users UserResolver, media MediaClient) *Service {
	return &Service{
		repository: repository,
		users:      users,
		media:      media,
	}
}

func (s *Service) Create(
	ctx context.Context,
	authorID uuid.UUID,
	text string,
	photoIDs []uuid.UUID,
) (model.Post, error) {
	text = strings.TrimSpace(text)
	photoIDs = uniqueIDs(photoIDs)

	if text == "" && len(photoIDs) == 0 {
		return model.Post{}, fmt.Errorf("%w: post must contain text or at least one photo", errs.ErrInvalidRequest)
	}
	if len([]rune(text)) > maxPostTextLength {
		return model.Post{}, fmt.Errorf("%w: post text is too long", errs.ErrInvalidRequest)
	}
	if len(photoIDs) > maxPostPhotos {
		return model.Post{}, fmt.Errorf("%w: at most %d photos are allowed", errs.ErrInvalidRequest, maxPostPhotos)
	}

	post := model.Post{
		ID:        uuid.NewV7(),
		AuthorID:  authorID,
		Text:      text,
		CreatedAt: time.Now(),
	}

	if len(photoIDs) > 0 {
		if s.media == nil {
			return model.Post{}, fmt.Errorf("%w: media client is not configured", errs.ErrExternalService)
		}

		assets, err := s.media.Attach(
			ctx,
			photoIDs,
			authorID,
			resourceTypePost,
			post.ID,
		)
		if err != nil {
			return model.Post{}, fmt.Errorf("attach post photos: %w", err)
		}

		byID := make(map[uuid.UUID]model.MediaAsset, len(assets))
		for _, asset := range assets {
			byID[asset.ID] = asset
		}

		post.Photos = make([]model.PostPhoto, 0, len(photoIDs))
		for position, mediaID := range photoIDs {
			if _, ok := byID[mediaID]; !ok {
				s.detachPostMedia(ctx, post.ID)
				return model.Post{}, fmt.Errorf("%w: media %v is unavailable", errs.ErrExternalService, mediaID)
			}

			post.Photos = append(post.Photos, model.PostPhoto{
				MediaID:  mediaID,
				Position: position,
			})
		}
	}

	if err := s.repository.Create(ctx, &post, post.Photos...); err != nil {
		s.detachPostMedia(ctx, post.ID)
		return model.Post{}, fmt.Errorf("create post: %w", err)
	}
	slog.DebugContext(ctx, "post_created", "post_id", post.ID, "author_id", authorID)
	metrics.IncFeedPostCreated()

	audit.Success(
		ctx,
		"post.created",
		slog.Any("actor_id", authorID),
		slog.Any("post_id", post.ID),
	)

	return post, nil
}

func (s *Service) Get(ctx context.Context, postID, viewerID uuid.UUID) (model.Post, error) {
	post, err := s.repository.Get(ctx, postID, viewerID)
	if err != nil {
		return model.Post{}, mapRepositoryError(err, "get post %v", postID)
	}

	if err := s.hydrateAuthors(ctx, []*model.Post{&post}); err != nil {
		return model.Post{}, err
	}
	if err := s.hydratePhotos(ctx, []*model.Post{&post}); err != nil {
		return model.Post{}, err
	}

	return post, nil
}

func (s *Service) Delete(ctx context.Context, postID, requesterID uuid.UUID) error {
	post, err := s.repository.Get(ctx, postID, requesterID)
	if err != nil {
		return mapRepositoryError(err, "get post %v before delete", postID)
	}

	if post.AuthorID != requesterID {
		return fmt.Errorf("%w: user %v does not own post %v", errs.ErrForbidden, requesterID, postID)
	}

	if err := s.repository.Delete(ctx, postID); err != nil {
		return mapRepositoryError(err, "delete post %v", postID)
	}
	s.detachPostMedia(ctx, postID)
	slog.DebugContext(ctx, "post_deleted", "post_id", postID)

	audit.Success(
		ctx,
		"post.deleted",
		slog.Any("actor_id", requesterID),
		slog.Any("post_id", postID),
	)

	return nil
}

func (s *Service) GetFeed(
	ctx context.Context,
	viewerID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]model.Post, *uuid.UUID, error) {
	posts, err := s.repository.GetFeed(ctx, viewerID, from, count)
	if err != nil {
		return nil, nil, fmt.Errorf("get feed of %v: %w", viewerID, err)
	}

	postPtrs := make([]*model.Post, len(posts))
	for i := range posts {
		postPtrs[i] = &posts[i]
	}

	if err := s.hydrateAuthors(ctx, postPtrs); err != nil {
		return nil, nil, err
	}
	if err := s.hydratePhotos(ctx, postPtrs); err != nil {
		return nil, nil, err
	}

	return posts, nextCursor(posts, count), nil
}

func (s *Service) GetByAuthor(
	ctx context.Context,
	authorID uuid.UUID,
	viewerID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]model.Post, *uuid.UUID, error) {
	if _, err := s.users.GetUserByID(ctx, authorID); err != nil {
		return nil, nil, fmt.Errorf("resolve author %v: %w", authorID, err)
	}

	posts, err := s.repository.GetByAuthor(ctx, authorID, viewerID, from, count)
	if err != nil {
		return nil, nil, fmt.Errorf("get posts of %v: %w", authorID, err)
	}

	postPtrs := make([]*model.Post, len(posts))
	for i := range posts {
		postPtrs[i] = &posts[i]
	}

	if err := s.hydrateAuthors(ctx, postPtrs); err != nil {
		return nil, nil, err
	}
	if err := s.hydratePhotos(ctx, postPtrs); err != nil {
		return nil, nil, err
	}

	return posts, nextCursor(posts, count), nil
}

func (s *Service) CountByAuthor(ctx context.Context, authorID uuid.UUID) (int, error) {
	count, err := s.repository.CountByAuthor(ctx, authorID)
	if err != nil {
		return 0, fmt.Errorf("count posts of %v: %w", authorID, err)
	}

	return count, nil
}

func (s *Service) hydrateAuthors(ctx context.Context, posts []*model.Post) error {
	if len(posts) == 0 {
		return nil
	}

	userIDs := make([]uuid.UUID, 0, len(posts))
	for _, post := range posts {
		userIDs = append(userIDs, post.AuthorID)
	}

	infos, err := s.users.GetUserInfos(ctx, userIDs)
	if err != nil {
		return fmt.Errorf("resolve post authors: %w", err)
	}

	for _, post := range posts {
		info := infos[post.AuthorID]
		post.AuthorLogin = info.Login
		post.AuthorNickname = info.DisplayName()
	}

	return nil
}

func (s *Service) hydratePhotos(ctx context.Context, posts []*model.Post) error {
	if len(posts) == 0 {
		return nil
	}

	postIDs := make([]uuid.UUID, 0, len(posts))
	for _, post := range posts {
		postIDs = append(postIDs, post.ID)
	}

	photoMap, err := s.repository.GetPhotos(ctx, postIDs)
	if err != nil {
		return fmt.Errorf("get post photos: %w", err)
	}

	mediaIDSet := make(map[uuid.UUID]struct{})
	mediaIDs := make([]uuid.UUID, 0)
	for _, photos := range photoMap {
		for _, photo := range photos {
			if _, ok := mediaIDSet[photo.MediaID]; ok {
				continue
			}
			mediaIDSet[photo.MediaID] = struct{}{}
			mediaIDs = append(mediaIDs, photo.MediaID)
		}
	}

	assetsByID := make(map[uuid.UUID]model.MediaAsset, len(mediaIDs))
	if len(mediaIDs) > 0 && s.media != nil {
		assets, mediaErr := s.media.GetMany(ctx, mediaIDs)
		if mediaErr != nil {
			// A media-service outage must not take the whole feed down. Text
			// posts remain readable; images are omitted until the next load.
			slog.WarnContext(ctx, "post_photos_unavailable", "error", mediaErr)
		} else {
			for _, asset := range assets {
				assetsByID[asset.ID] = asset
			}
		}
	}

	for _, post := range posts {
		refs := photoMap[post.ID]
		photos := make([]model.PostPhoto, 0, len(refs))
		for _, ref := range refs {
			asset, ok := assetsByID[ref.MediaID]
			if !ok {
				continue
			}

			ref.URL = asset.URL
			ref.ThumbURL = asset.ThumbURL
			ref.Width = asset.Width
			ref.Height = asset.Height
			photos = append(photos, ref)
		}
		post.Photos = photos
	}

	return nil
}

func (s *Service) detachPostMedia(ctx context.Context, postID uuid.UUID) {
	if s.media == nil {
		return
	}

	if err := s.media.Detach(ctx, resourceTypePost, postID); err != nil {
		slog.WarnContext(ctx, "post_media_detach_failed", "post_id", postID, "error", err)
	}
}

func uniqueIDs(ids []uuid.UUID) []uuid.UUID {
	result := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil() {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}

	return result
}

func nextCursor(posts []model.Post, count int) *uuid.UUID {
	if len(posts) == 0 || len(posts) < count {
		return nil
	}

	cursor := posts[len(posts)-1].ID

	return &cursor
}

func mapRepositoryError(err error, format string, args ...any) error {
	if errors.Is(err, repository.ErrNotFound) {
		return fmt.Errorf("%w: %s", errs.ErrPostNotFound, fmt.Sprintf(format, args...))
	}

	return fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), err)
}
