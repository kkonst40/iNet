package media

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-media/internal/domain/errors"
	"github.com/kkonst40/svc-media/internal/domain/model"
	"github.com/kkonst40/svc-media/internal/repository"
	"github.com/kkonst40/svc-media/internal/service/imaging"
)

func TestUploadStoresPublicPostAndPrivateChatAssets(t *testing.T) {
	repo := newFakeRepository()
	store := newFakeStorage()
	service := newTestService(repo, store)

	postAsset, err := service.Upload(
		context.Background(),
		uuid.NewV7(),
		model.PurposePost,
		[]byte("post-image"),
		"image/jpeg",
		"photo.jpg",
	)
	if err != nil {
		t.Fatalf("Upload(post) error = %v", err)
	}
	if postAsset.Visibility != model.VisibilityPublic || postAsset.Bucket != "media-public" {
		t.Fatalf("post asset = %+v", postAsset)
	}
	if postAsset.Status != model.StatusPending || postAsset.ExpiresAt == nil {
		t.Fatalf("post asset status/expiry = %s / %v", postAsset.Status, postAsset.ExpiresAt)
	}
	if len(store.puts) != 2 {
		t.Fatalf("stored objects = %d, want 2", len(store.puts))
	}
	if service.PublicURL(postAsset) == "" || service.ThumbURL(postAsset) == "" {
		t.Fatal("public post asset has no URLs")
	}

	chatAsset, err := service.Upload(
		context.Background(),
		uuid.NewV7(),
		model.PurposeChat,
		[]byte("chat-image"),
		"image/jpeg",
		"chat.jpg",
	)
	if err != nil {
		t.Fatalf("Upload(chat) error = %v", err)
	}
	if chatAsset.Visibility != model.VisibilityPrivate || chatAsset.Bucket != "media-private" {
		t.Fatalf("chat asset = %+v", chatAsset)
	}
	if service.PublicURL(chatAsset) != "" || service.ThumbURL(chatAsset) != "" {
		t.Fatal("private chat asset exposed a public URL")
	}
}

func TestDeletePendingRequiresOwnerAndPendingStatus(t *testing.T) {
	repo := newFakeRepository()
	store := newFakeStorage()
	service := newTestService(repo, store)
	ownerID := uuid.NewV7()

	asset, err := service.Upload(
		context.Background(),
		ownerID,
		model.PurposePost,
		[]byte("post-image"),
		"image/jpeg",
		"photo.jpg",
	)
	if err != nil {
		t.Fatalf("Upload() error = %v", err)
	}

	if err := service.DeletePending(context.Background(), asset.ID, uuid.NewV7()); !errors.Is(err, errs.ErrForbidden) {
		t.Fatalf("DeletePending(other owner) error = %v, want ErrForbidden", err)
	}
	if err := service.DeletePending(context.Background(), asset.ID, ownerID); err != nil {
		t.Fatalf("DeletePending() error = %v", err)
	}
	if len(repo.assets) != 0 {
		t.Fatalf("asset rows left = %d", len(repo.assets))
	}
	if len(store.deletes) != 2 {
		t.Fatalf("deleted objects = %d, want 2", len(store.deletes))
	}

	attached := model.Asset{
		ID:         uuid.NewV7(),
		OwnerID:    ownerID,
		Purpose:    model.PurposePost,
		Visibility: model.VisibilityPublic,
		Bucket:     "media-public",
		ObjectKey:  "a.jpg",
		ThumbKey:   "a_thumb.jpg",
		Status:     model.StatusAttached,
	}
	repo.assets[attached.ID] = attached

	if err := service.DeletePending(context.Background(), attached.ID, ownerID); !errors.Is(err, errs.ErrConflict) {
		t.Fatalf("DeletePending(attached) error = %v, want ErrConflict", err)
	}
}

func TestDetachDeletesOrphanedObjects(t *testing.T) {
	repo := newFakeRepository()
	store := newFakeStorage()
	service := newTestService(repo, store)

	asset := model.Asset{
		ID:         uuid.NewV7(),
		Purpose:    model.PurposePost,
		Visibility: model.VisibilityPublic,
		Bucket:     "media-public",
		ObjectKey:  "a.jpg",
		ThumbKey:   "a_thumb.jpg",
		Status:     model.StatusDeleting,
	}
	repo.detachAssets = []model.Asset{asset}

	if err := service.Detach(context.Background(), "post", uuid.NewV7()); err != nil {
		t.Fatalf("Detach() error = %v", err)
	}
	if len(store.deletes) != 2 {
		t.Fatalf("deleted objects = %d, want 2", len(store.deletes))
	}
	if len(repo.deleted) != 1 || repo.deleted[0] != asset.ID {
		t.Fatalf("deleted rows = %v", repo.deleted)
	}
}

func TestOpenSelectsVariant(t *testing.T) {
	repo := newFakeRepository()
	store := newFakeStorage()
	service := newTestService(repo, store)

	asset := model.Asset{
		ID:               uuid.NewV7(),
		Purpose:          model.PurposePost,
		Visibility:       model.VisibilityPublic,
		Bucket:           "media-public",
		ObjectKey:        "a.jpg",
		ThumbKey:         "a_thumb.jpg",
		ContentType:      "image/jpeg",
		SizeBytes:        100,
		ThumbContentType: "image/jpeg",
		ThumbSizeBytes:   20,
	}
	repo.assets[asset.ID] = asset

	content, err := service.Open(context.Background(), asset.ID, "thumb")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() {
		_ = content.Reader.Close()
	}()

	if content.SizeBytes != 20 {
		t.Fatalf("size = %d, want 20", content.SizeBytes)
	}
	if _, err := service.Open(context.Background(), asset.ID, "unknown"); !errors.Is(err, errs.ErrInvalidRequest) {
		t.Fatalf("Open(unknown) error = %v, want ErrInvalidRequest", err)
	}
}

func TestUploadStoresChatDocument(t *testing.T) {
	repo := newFakeRepository()
	store := newFakeStorage()
	service := New(repo, store, fakeProcessor{document: true}, Config{
		MaxUploadBytes:    10 << 20,
		PendingTTL:        24 * time.Hour,
		MaxConcurrentJobs: 1,
	})

	ownerID := uuid.NewV7()
	data := []byte("%PDF-1.4 document")

	asset, err := service.Upload(
		context.Background(),
		ownerID,
		model.PurposeChat,
		data,
		"application/pdf",
		`  reports\Договор.pdf  `,
	)
	if err != nil {
		t.Fatalf("Upload(document) error = %v", err)
	}
	if asset.Kind != model.KindDocument {
		t.Fatalf("kind = %s, want document", asset.Kind)
	}
	if asset.FileName != "Договор.pdf" {
		t.Fatalf("file name = %q", asset.FileName)
	}
	if asset.ThumbKey != "" || asset.ThumbSizeBytes != 0 || asset.Width != 0 || asset.Height != 0 {
		t.Fatalf("document thumbnail fields = %+v", asset)
	}
	if asset.Visibility != model.VisibilityPrivate || asset.Bucket != "media-private" {
		t.Fatalf("document asset = %+v", asset)
	}
	if len(store.puts) != 1 {
		t.Fatalf("stored objects = %d, want 1", len(store.puts))
	}
	if _, ok := store.puts["media-private/"+asset.ObjectKey]; !ok {
		t.Fatalf("stored keys = %v", store.puts)
	}
	if !strings.HasSuffix(asset.ObjectKey, ".pdf") {
		t.Fatalf("object key = %q, want .pdf suffix", asset.ObjectKey)
	}
	if service.PublicURL(asset) != "" || service.ThumbURL(asset) != "" {
		t.Fatal("private document exposed a public URL")
	}

	content, err := service.Open(context.Background(), asset.ID, "full")
	if err != nil {
		t.Fatalf("Open(full) error = %v", err)
	}
	defer func() {
		_ = content.Reader.Close()
	}()
	if content.Kind != model.KindDocument || content.FileName != "Договор.pdf" {
		t.Fatalf("content = %+v", content)
	}
	if _, err := service.Open(context.Background(), asset.ID, "thumb"); !errors.Is(err, errs.ErrMediaNotFound) {
		t.Fatalf("Open(thumb) error = %v, want ErrMediaNotFound", err)
	}
}

func newTestService(repo Repository, store Storage) *Service {
	return New(repo, store, fakeProcessor{}, Config{
		MaxUploadBytes:    10 << 20,
		PendingTTL:        24 * time.Hour,
		MaxConcurrentJobs: 1,
	})
}

type fakeProcessor struct {
	document bool
}

func (p fakeProcessor) Supports(_ []byte) bool {
	return !p.document
}

func (fakeProcessor) Process(_ []byte, _ model.Purpose) (imaging.Result, error) {
	return imaging.Result{
		Full:             []byte("full-image"),
		Thumb:            []byte("thumb"),
		ContentType:      "image/jpeg",
		Ext:              ".jpg",
		Width:            800,
		Height:           600,
		ThumbWidth:       320,
		ThumbHeight:      240,
		ThumbContentType: "image/jpeg",
	}, nil
}

type fakeStorage struct {
	puts    map[string][]byte
	deletes []string
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{puts: make(map[string][]byte)}
}

func (s *fakeStorage) Put(_ context.Context, bucket, key string, data []byte, _ string) error {
	s.puts[bucket+"/"+key] = data
	return nil
}

func (s *fakeStorage) Delete(_ context.Context, bucket, key string) error {
	s.deletes = append(s.deletes, bucket+"/"+key)
	return nil
}

func (s *fakeStorage) Open(_ context.Context, _, _ string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader([]byte("image"))), nil
}

func (s *fakeStorage) PublicURL(key string) string {
	return "/media/posts/" + key
}

func (s *fakeStorage) PublicBucket() string {
	return "media-public"
}

func (s *fakeStorage) PrivateBucket() string {
	return "media-private"
}

type fakeRepository struct {
	assets       map[uuid.UUID]model.Asset
	links        map[uuid.UUID][]model.Link
	detachAssets []model.Asset
	deleted      []uuid.UUID
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{
		assets: make(map[uuid.UUID]model.Asset),
		links:  make(map[uuid.UUID][]model.Link),
	}
}

func (r *fakeRepository) Create(_ context.Context, asset *model.Asset) error {
	r.assets[asset.ID] = *asset
	return nil
}

func (r *fakeRepository) Get(_ context.Context, mediaID uuid.UUID) (model.Asset, error) {
	asset, ok := r.assets[mediaID]
	if !ok {
		return model.Asset{}, repository.ErrNotFound
	}
	return asset, nil
}

func (r *fakeRepository) GetMany(_ context.Context, mediaIDs []uuid.UUID) ([]model.Asset, error) {
	result := make([]model.Asset, 0, len(mediaIDs))
	for _, mediaID := range mediaIDs {
		if asset, ok := r.assets[mediaID]; ok {
			result = append(result, asset)
		}
	}
	return result, nil
}

func (r *fakeRepository) Attach(
	_ context.Context,
	mediaIDs []uuid.UUID,
	ownerID uuid.UUID,
	expectedPurpose model.Purpose,
	_ string,
	_ uuid.UUID,
	_ bool,
) ([]model.Asset, error) {
	result := make([]model.Asset, 0, len(mediaIDs))
	for _, mediaID := range mediaIDs {
		asset, ok := r.assets[mediaID]
		if !ok {
			return nil, repository.ErrNotFound
		}
		if asset.OwnerID != ownerID {
			return nil, repository.ErrForbidden
		}
		if asset.Purpose != expectedPurpose {
			return nil, repository.ErrConflict
		}
		asset.Status = model.StatusAttached
		r.assets[mediaID] = asset
		result = append(result, asset)
	}
	return result, nil
}

func (r *fakeRepository) Link(
	_ context.Context,
	mediaIDs []uuid.UUID,
	_ string,
	_ uuid.UUID,
) ([]model.Asset, error) {
	result := make([]model.Asset, 0, len(mediaIDs))
	for _, mediaID := range mediaIDs {
		asset, ok := r.assets[mediaID]
		if !ok {
			return nil, repository.ErrNotFound
		}
		asset.Status = model.StatusAttached
		r.assets[mediaID] = asset
		result = append(result, asset)
	}
	return result, nil
}

func (r *fakeRepository) Detach(_ context.Context, _ string, _ uuid.UUID) ([]model.Asset, error) {
	return r.detachAssets, nil
}

func (r *fakeRepository) Delete(_ context.Context, mediaID uuid.UUID) error {
	delete(r.assets, mediaID)
	r.deleted = append(r.deleted, mediaID)
	return nil
}

func (r *fakeRepository) ClaimForCleanup(
	_ context.Context,
	mediaID uuid.UUID,
	_ time.Time,
) (bool, error) {
	_, ok := r.assets[mediaID]
	return ok, nil
}

func (r *fakeRepository) CleanupCandidates(_ context.Context, _ time.Time, _ int) ([]model.Asset, error) {
	return nil, nil
}
