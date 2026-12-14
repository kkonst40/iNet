package post

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-feed/internal/domain/errors"
	"github.com/kkonst40/svc-feed/internal/domain/model"
	"github.com/kkonst40/svc-feed/internal/repository"
)

func TestCreatePhotoOnlyPostAttachesMedia(t *testing.T) {
	mediaID := uuid.NewV7()
	media := &fakeMedia{
		assets: []model.MediaAsset{{
			ID:       mediaID,
			Width:    800,
			Height:   600,
			URL:      "/media/posts/a.jpg",
			ThumbURL: "/media/posts/a_thumb.jpg",
		}},
	}
	repo := &fakeRepository{}
	service := New(repo, fakeUsers{}, media)

	post, err := service.Create(
		context.Background(),
		uuid.NewV7(),
		"",
		[]uuid.UUID{mediaID},
	)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if !media.attached {
		t.Fatal("media was not attached")
	}
	if len(post.Photos) != 1 || post.Photos[0].MediaID != mediaID || post.Photos[0].Position != 0 {
		t.Fatalf("post photos = %+v", post.Photos)
	}
	if len(repo.createdPhotos) != 1 || repo.createdPhotos[0].MediaID != mediaID {
		t.Fatalf("repository photos = %+v", repo.createdPhotos)
	}
}

func TestCreateRejectsEmptyAndTooManyPhotos(t *testing.T) {
	service := New(&fakeRepository{}, fakeUsers{}, &fakeMedia{})

	_, err := service.Create(context.Background(), uuid.NewV7(), "", nil)
	if !errors.Is(err, errs.ErrInvalidRequest) {
		t.Fatalf("empty post error = %v, want ErrInvalidRequest", err)
	}

	ids := make([]uuid.UUID, 0, maxPostPhotos+1)
	for range maxPostPhotos + 1 {
		ids = append(ids, uuid.NewV7())
	}

	_, err = service.Create(context.Background(), uuid.NewV7(), "", ids)
	if !errors.Is(err, errs.ErrInvalidRequest) {
		t.Fatalf("too many photos error = %v, want ErrInvalidRequest", err)
	}
}

func TestTextOnlyPostDoesNotCallMedia(t *testing.T) {
	media := &fakeMedia{}
	service := New(&fakeRepository{}, fakeUsers{}, media)

	if _, err := service.Create(context.Background(), uuid.NewV7(), "hello", nil); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if media.attached {
		t.Fatal("media was attached for a text-only post")
	}
}

func TestGetHydratesPhotoMetadata(t *testing.T) {
	postID := uuid.NewV7()
	mediaID := uuid.NewV7()
	repo := &fakeRepository{
		post: model.Post{
			ID:        postID,
			AuthorID:  uuid.NewV7(),
			Text:      "with photo",
			CreatedAt: time.Now(),
		},
		photos: map[uuid.UUID][]model.PostPhoto{
			postID: {{MediaID: mediaID, Position: 0}},
		},
	}
	media := &fakeMedia{
		assets: []model.MediaAsset{{
			ID:       mediaID,
			Width:    1024,
			Height:   768,
			URL:      "/media/posts/b.jpg",
			ThumbURL: "/media/posts/b_thumb.jpg",
		}},
	}
	service := New(repo, fakeUsers{}, media)

	post, err := service.Get(context.Background(), postID, uuid.NewV7())
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if len(post.Photos) != 1 {
		t.Fatalf("photos = %+v", post.Photos)
	}
	if post.Photos[0].URL != "/media/posts/b.jpg" || post.Photos[0].Width != 1024 {
		t.Fatalf("photo metadata = %+v", post.Photos[0])
	}
}

func TestDeleteDetachesPostMedia(t *testing.T) {
	postID := uuid.NewV7()
	authorID := uuid.NewV7()
	repo := &fakeRepository{post: model.Post{ID: postID, AuthorID: authorID}}
	media := &fakeMedia{}
	service := New(repo, fakeUsers{}, media)

	if err := service.Delete(context.Background(), postID, authorID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if !media.detached || media.detachedPostID != postID {
		t.Fatalf("detach = %v / %v", media.detached, media.detachedPostID)
	}
}

type fakeRepository struct {
	post          model.Post
	photos        map[uuid.UUID][]model.PostPhoto
	createdPhotos []model.PostPhoto
	deleted       bool
}

func (r *fakeRepository) Create(
	_ context.Context,
	post *model.Post,
	photos ...model.PostPhoto,
) error {
	r.post = *post
	r.createdPhotos = photos
	return nil
}

func (r *fakeRepository) Get(_ context.Context, _, _ uuid.UUID) (model.Post, error) {
	if r.post.ID == uuid.Nil() {
		return model.Post{}, repository.ErrNotFound
	}
	return r.post, nil
}

func (r *fakeRepository) Delete(_ context.Context, _ uuid.UUID) error {
	r.deleted = true
	return nil
}

func (r *fakeRepository) GetFeed(_ context.Context, _ uuid.UUID, _ uuid.UUID, _ int) ([]model.Post, error) {
	return nil, nil
}

func (r *fakeRepository) GetByAuthor(
	_ context.Context,
	_ uuid.UUID,
	_ uuid.UUID,
	_ uuid.UUID,
	_ int,
) ([]model.Post, error) {
	return nil, nil
}

func (r *fakeRepository) GetPhotos(
	_ context.Context,
	_ []uuid.UUID,
) (map[uuid.UUID][]model.PostPhoto, error) {
	return r.photos, nil
}

func (r *fakeRepository) CountByAuthor(_ context.Context, _ uuid.UUID) (int, error) {
	return 0, nil
}

type fakeUsers struct{}

func (fakeUsers) GetUserInfos(
	_ context.Context,
	_ []uuid.UUID,
) (map[uuid.UUID]model.UserInfo, error) {
	return map[uuid.UUID]model.UserInfo{}, nil
}

func (fakeUsers) GetUserByID(_ context.Context, _ uuid.UUID) (model.UserInfo, error) {
	return model.UserInfo{ID: uuid.NewV7(), Login: "user"}, nil
}

type fakeMedia struct {
	assets         []model.MediaAsset
	attached       bool
	detached       bool
	detachedPostID uuid.UUID
}

func (m *fakeMedia) Attach(
	_ context.Context,
	_ []uuid.UUID,
	_ uuid.UUID,
	_ string,
	_ uuid.UUID,
) ([]model.MediaAsset, error) {
	m.attached = true
	return m.assets, nil
}

func (m *fakeMedia) Detach(_ context.Context, _ string, postID uuid.UUID) error {
	m.detached = true
	m.detachedPostID = postID
	return nil
}

func (m *fakeMedia) GetMany(_ context.Context, _ []uuid.UUID) ([]model.MediaAsset, error) {
	return m.assets, nil
}
