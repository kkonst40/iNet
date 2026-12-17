package media

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"strings"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-media/internal/domain/errors"
	"github.com/kkonst40/svc-media/internal/domain/model"
	"github.com/kkonst40/svc-media/internal/observability/audit"
	"github.com/kkonst40/svc-media/internal/observability/metrics"
	"github.com/kkonst40/svc-media/internal/repository"
	"github.com/kkonst40/svc-media/internal/service/imaging"
)

const (
	resourceTypePost        = "post"
	resourceTypeChatMessage = "chat_message"

	maxAttachBatch = 50
	maxBatchIDs    = 200
	cleanupBatch   = 100
)

type Repository interface {
	Create(ctx context.Context, asset *model.Asset) error
	Get(ctx context.Context, mediaID uuid.UUID) (model.Asset, error)
	GetMany(ctx context.Context, mediaIDs []uuid.UUID) ([]model.Asset, error)
	Attach(
		ctx context.Context,
		mediaIDs []uuid.UUID,
		ownerID uuid.UUID,
		expectedPurpose model.Purpose,
		resourceType string,
		resourceID uuid.UUID,
		allowExisting bool,
	) ([]model.Asset, error)
	Link(
		ctx context.Context,
		mediaIDs []uuid.UUID,
		resourceType string,
		resourceID uuid.UUID,
	) ([]model.Asset, error)
	Detach(ctx context.Context, resourceType string, resourceID uuid.UUID) ([]model.Asset, error)
	Delete(ctx context.Context, mediaID uuid.UUID) error
	ClaimForCleanup(ctx context.Context, mediaID uuid.UUID, now time.Time) (bool, error)
	CleanupCandidates(ctx context.Context, now time.Time, limit int) ([]model.Asset, error)
}

type Storage interface {
	Put(ctx context.Context, bucket, key string, data []byte, contentType string) error
	Delete(ctx context.Context, bucket, key string) error
	Open(ctx context.Context, bucket, key string) (io.ReadCloser, error)
	PublicURL(key string) string
	PublicBucket() string
	PrivateBucket() string
}

type Processor interface {
	Process(data []byte, purpose model.Purpose) (imaging.Result, error)
	Supports(data []byte) bool
}

type Config struct {
	MaxUploadBytes    int64
	PendingTTL        time.Duration
	MaxConcurrentJobs int
}

type Service struct {
	repo      Repository
	storage   Storage
	processor Processor
	cfg       Config
	jobs      chan struct{}
}

func New(repo Repository, storage Storage, processor Processor, cfg Config) *Service {
	if cfg.MaxConcurrentJobs <= 0 {
		cfg.MaxConcurrentJobs = 1
	}

	return &Service{
		repo:      repo,
		storage:   storage,
		processor: processor,
		cfg:       cfg,
		jobs:      make(chan struct{}, cfg.MaxConcurrentJobs),
	}
}

func (s *Service) Upload(
	ctx context.Context,
	ownerID uuid.UUID,
	purpose model.Purpose,
	data []byte,
	contentType string,
	fileName string,
) (result model.Asset, err error) {
	purposeLabel := "unknown"
	if purpose.Valid() {
		purposeLabel = string(purpose)
	}

	defer func() {
		kind := string(result.Kind)
		if kind == "" {
			kind = "unknown"
		}

		metrics.IncMediaUpload(purposeLabel, kind, uploadResult(err))
		if err == nil {
			metrics.ObserveMediaUploadBytes(purposeLabel, kind, int64(len(data)))
		}
	}()

	if !purpose.Valid() {
		return model.Asset{}, fmt.Errorf("%w: unknown purpose", errs.ErrInvalidRequest)
	}
	if len(data) == 0 {
		return model.Asset{}, fmt.Errorf("%w: file is empty", errs.ErrInvalidRequest)
	}
	if int64(len(data)) > s.cfg.MaxUploadBytes {
		return model.Asset{}, fmt.Errorf(
			"%w: file must be at most %d bytes",
			errs.ErrTooLarge,
			s.cfg.MaxUploadBytes,
		)
	}

	fileName = sanitizeFileName(fileName)

	waitStart := time.Now()
	select {
	case s.jobs <- struct{}{}:
		metrics.ObserveMediaQueueWait(purposeLabel, time.Since(waitStart))
		metrics.IncMediaProcessingInFlight()
		defer func() {
			metrics.DecMediaProcessingInFlight()
			<-s.jobs
		}()
	case <-ctx.Done():
		metrics.ObserveMediaQueueWait(purposeLabel, time.Since(waitStart))
		return model.Asset{}, ctx.Err()
	}

	var asset model.Asset
	if purpose == model.PurposePost || s.processor.Supports(data) {
		asset, err = s.uploadImage(ctx, ownerID, purpose, data, fileName)
	} else {
		asset, err = s.uploadDocument(ctx, ownerID, purpose, data, contentType, fileName)
	}
	if err != nil {
		return model.Asset{}, err
	}

	audit.Success(
		ctx,
		"media.uploaded",
		slog.Any("actor_id", ownerID),
		slog.Any("media_id", asset.ID),
		slog.String("purpose", string(purpose)),
		slog.String("kind", string(asset.Kind)),
		slog.Int64("size_bytes", asset.SizeBytes),
	)

	return asset, nil
}

func (s *Service) uploadImage(
	ctx context.Context,
	ownerID uuid.UUID,
	purpose model.Purpose,
	data []byte,
	fileName string,
) (model.Asset, error) {
	processStart := time.Now()
	result, err := s.processor.Process(data, purpose)
	metrics.ObserveMediaImageProcessingDuration(string(purpose), time.Since(processStart))
	if err != nil {
		metrics.IncMediaImageProcessingError(string(purpose), imageProcessingErrorReason(err))
		return model.Asset{}, err
	}

	mediaID := uuid.NewV7()
	prefix := ownerID.String() + "/" + mediaID.String()
	objectKey := prefix + result.Ext
	thumbKey := prefix + "_thumb" + result.Ext
	bucket := s.bucketFor(purpose)

	if err := s.storage.Put(ctx, bucket, objectKey, result.Full, result.ContentType); err != nil {
		return model.Asset{}, fmt.Errorf("%w: store file: %w", errs.ErrStorage, err)
	}
	if err := s.storage.Put(ctx, bucket, thumbKey, result.Thumb, result.ThumbContentType); err != nil {
		s.deleteObject(ctx, bucket, objectKey, "upload_cleanup_failed")
		return model.Asset{}, fmt.Errorf("%w: store thumbnail: %w", errs.ErrStorage, err)
	}

	now := time.Now()
	expiresAt := now.Add(s.cfg.PendingTTL)
	asset := model.Asset{
		ID:               mediaID,
		OwnerID:          ownerID,
		Purpose:          purpose,
		Visibility:       purpose.Visibility(),
		Kind:             model.KindImage,
		FileName:         fileName,
		Bucket:           bucket,
		ObjectKey:        objectKey,
		ThumbKey:         thumbKey,
		ContentType:      result.ContentType,
		SizeBytes:        int64(len(result.Full)),
		ThumbContentType: result.ThumbContentType,
		ThumbSizeBytes:   int64(len(result.Thumb)),
		Width:            result.Width,
		Height:           result.Height,
		Status:           model.StatusPending,
		CreatedAt:        now,
		ExpiresAt:        &expiresAt,
	}

	if err := s.repo.Create(ctx, &asset); err != nil {
		s.deleteObject(ctx, bucket, objectKey, "upload_cleanup_failed")
		s.deleteObject(ctx, bucket, thumbKey, "upload_thumbnail_cleanup_failed")
		return model.Asset{}, mapRepositoryError(err, "create media asset")
	}

	slog.DebugContext(ctx, "media_uploaded",
		"media_id", mediaID,
		"owner_id", ownerID,
		"purpose", purpose,
		"kind", asset.Kind,
		"bytes", asset.SizeBytes,
	)

	return asset, nil
}

func (s *Service) uploadDocument(
	ctx context.Context,
	ownerID uuid.UUID,
	purpose model.Purpose,
	data []byte,
	contentType string,
	fileName string,
) (model.Asset, error) {
	mediaID := uuid.NewV7()
	objectKey := ownerID.String() + "/" + mediaID.String() + documentExtension(fileName)
	bucket := s.bucketFor(purpose)
	contentType = documentContentType(contentType)

	if err := s.storage.Put(ctx, bucket, objectKey, data, contentType); err != nil {
		return model.Asset{}, fmt.Errorf("%w: store file: %w", errs.ErrStorage, err)
	}

	now := time.Now()
	expiresAt := now.Add(s.cfg.PendingTTL)
	asset := model.Asset{
		ID:          mediaID,
		OwnerID:     ownerID,
		Purpose:     purpose,
		Visibility:  purpose.Visibility(),
		Kind:        model.KindDocument,
		FileName:    fileName,
		Bucket:      bucket,
		ObjectKey:   objectKey,
		ContentType: contentType,
		SizeBytes:   int64(len(data)),
		Status:      model.StatusPending,
		CreatedAt:   now,
		ExpiresAt:   &expiresAt,
	}

	if err := s.repo.Create(ctx, &asset); err != nil {
		s.deleteObject(ctx, bucket, objectKey, "upload_cleanup_failed")
		return model.Asset{}, mapRepositoryError(err, "create media asset")
	}

	slog.DebugContext(ctx, "media_uploaded",
		"media_id", mediaID,
		"owner_id", ownerID,
		"purpose", purpose,
		"kind", asset.Kind,
		"bytes", asset.SizeBytes,
	)

	return asset, nil
}

func (s *Service) DeletePending(
	ctx context.Context,
	mediaID uuid.UUID,
	ownerID uuid.UUID,
) error {
	asset, err := s.repo.Get(ctx, mediaID)
	if err != nil {
		return mapRepositoryError(err, "get media %v", mediaID)
	}
	if asset.OwnerID != ownerID {
		return fmt.Errorf("%w: media %v", errs.ErrForbidden, mediaID)
	}
	if asset.Status != model.StatusPending {
		return fmt.Errorf("%w: media %v is already attached", errs.ErrConflict, mediaID)
	}

	if err := s.deleteAssetObjects(ctx, asset); err != nil {
		return fmt.Errorf("%w: delete pending media: %w", errs.ErrStorage, err)
	}
	if err := s.repo.Delete(ctx, mediaID); err != nil {
		return mapRepositoryError(err, "delete media %v", mediaID)
	}

	audit.Success(
		ctx,
		"media.deleted",
		slog.Any("actor_id", ownerID),
		slog.Any("media_id", mediaID),
	)

	return nil
}

func (s *Service) Attach(
	ctx context.Context,
	mediaIDs []uuid.UUID,
	ownerID uuid.UUID,
	resourceType string,
	resourceID uuid.UUID,
) ([]model.Asset, error) {
	mediaIDs = uniqueIDs(mediaIDs)
	if len(mediaIDs) == 0 {
		return nil, fmt.Errorf("%w: media_ids is empty", errs.ErrInvalidRequest)
	}
	if len(mediaIDs) > maxAttachBatch {
		return nil, fmt.Errorf("%w: too many media ids", errs.ErrInvalidRequest)
	}
	if ownerID == uuid.Nil() || resourceID == uuid.Nil() {
		return nil, fmt.Errorf("%w: owner_id and resource_id are required", errs.ErrInvalidRequest)
	}

	expectedPurpose, allowExisting, ok := resourcePurpose(resourceType)
	if !ok {
		return nil, fmt.Errorf("%w: unknown resource type", errs.ErrInvalidRequest)
	}

	assets, err := s.repo.Attach(
		ctx,
		mediaIDs,
		ownerID,
		expectedPurpose,
		resourceType,
		resourceID,
		allowExisting,
	)
	if err != nil {
		return nil, mapRepositoryError(err, "attach media to %s %v", resourceType, resourceID)
	}

	audit.Success(
		ctx,
		"media.attached",
		slog.Any("actor_id", ownerID),
		slog.String("resource_type", resourceType),
		slog.Any("resource_id", resourceID),
		slog.Any("media_ids", mediaIDs),
	)

	return assets, nil
}

func (s *Service) Link(
	ctx context.Context,
	mediaIDs []uuid.UUID,
	resourceType string,
	resourceID uuid.UUID,
) ([]model.Asset, error) {
	mediaIDs = uniqueIDs(mediaIDs)
	if len(mediaIDs) == 0 {
		return nil, fmt.Errorf("%w: media_ids is empty", errs.ErrInvalidRequest)
	}
	if len(mediaIDs) > maxAttachBatch {
		return nil, fmt.Errorf("%w: too many media ids", errs.ErrInvalidRequest)
	}
	if resourceType != resourceTypeChatMessage {
		return nil, fmt.Errorf("%w: link is only supported for chat_message", errs.ErrInvalidRequest)
	}
	if resourceID == uuid.Nil() {
		return nil, fmt.Errorf("%w: resource_id is required", errs.ErrInvalidRequest)
	}

	assets, err := s.repo.Link(ctx, mediaIDs, resourceType, resourceID)
	if err != nil {
		return nil, mapRepositoryError(err, "link media to %s %v", resourceType, resourceID)
	}

	audit.Success(
		ctx,
		"media.linked",
		slog.String("resource_type", resourceType),
		slog.Any("resource_id", resourceID),
		slog.Any("media_ids", mediaIDs),
	)

	return assets, nil
}

func (s *Service) Detach(ctx context.Context, resourceType string, resourceID uuid.UUID) error {
	if resourceID == uuid.Nil() {
		return fmt.Errorf("%w: resource_id is required", errs.ErrInvalidRequest)
	}
	if _, _, ok := resourcePurpose(resourceType); !ok {
		return fmt.Errorf("%w: unknown resource type", errs.ErrInvalidRequest)
	}

	assets, err := s.repo.Detach(ctx, resourceType, resourceID)
	if err != nil {
		return mapRepositoryError(err, "detach media from %s %v", resourceType, resourceID)
	}

	for _, asset := range assets {
		if err := s.deleteAssetObjects(ctx, asset); err != nil {
			slog.WarnContext(ctx, "media_object_delete_failed",
				"media_id", asset.ID,
				"error", err,
			)
			continue
		}
		if err := s.repo.Delete(ctx, asset.ID); err != nil {
			slog.WarnContext(ctx, "media_row_delete_failed",
				"media_id", asset.ID,
				"error", err,
			)
		}
	}

	audit.Success(
		ctx,
		"media.detached",
		slog.String("resource_type", resourceType),
		slog.Any("resource_id", resourceID),
		slog.Int("count", len(assets)),
	)

	return nil
}

func (s *Service) GetMany(
	ctx context.Context,
	mediaIDs []uuid.UUID,
) ([]model.Asset, error) {
	mediaIDs = uniqueIDs(mediaIDs)
	if len(mediaIDs) == 0 {
		return []model.Asset{}, nil
	}
	if len(mediaIDs) > maxBatchIDs {
		return nil, fmt.Errorf("%w: too many media ids", errs.ErrInvalidRequest)
	}

	assets, err := s.repo.GetMany(ctx, mediaIDs)
	if err != nil {
		return nil, mapRepositoryError(err, "get media batch")
	}

	return assets, nil
}

func (s *Service) Open(
	ctx context.Context,
	mediaID uuid.UUID,
	variant string,
) (model.Content, error) {
	asset, err := s.repo.Get(ctx, mediaID)
	if err != nil {
		return model.Content{}, mapRepositoryError(err, "get media %v", mediaID)
	}

	key := asset.ObjectKey
	contentType := asset.ContentType
	sizeBytes := asset.SizeBytes
	switch variant {
	case "", "full":
	case "thumb":
		if asset.Kind.IsDocument() {
			return model.Content{}, fmt.Errorf("%w: media %v", errs.ErrMediaNotFound, mediaID)
		}
		key = asset.ThumbKey
		contentType = asset.ThumbContentType
		sizeBytes = asset.ThumbSizeBytes
	default:
		return model.Content{}, fmt.Errorf("%w: unknown variant", errs.ErrInvalidRequest)
	}

	reader, err := s.storage.Open(ctx, asset.Bucket, key)
	if err != nil {
		return model.Content{}, fmt.Errorf("%w: open media: %w", errs.ErrStorage, err)
	}

	return model.Content{
		Reader:      reader,
		ContentType: contentType,
		SizeBytes:   sizeBytes,
		Private:     asset.Visibility == model.VisibilityPrivate,
		Kind:        asset.Kind,
		FileName:    asset.FileName,
	}, nil
}

func (s *Service) PublicURL(asset model.Asset) string {
	if !asset.IsPublic() {
		return ""
	}

	return s.storage.PublicURL(asset.ObjectKey)
}

func (s *Service) ThumbURL(asset model.Asset) string {
	if !asset.IsPublic() || asset.ThumbKey == "" {
		return ""
	}

	return s.storage.PublicURL(asset.ThumbKey)
}

// Cleanup removes expired pending uploads and completes failed deletions.
func (s *Service) Cleanup(ctx context.Context) {
	start := time.Now()
	runResult := "ok"
	deleted := 0
	defer func() {
		metrics.ObserveMediaCleanup(time.Since(start), runResult, deleted)
	}()

	assets, err := s.repo.CleanupCandidates(ctx, time.Now(), cleanupBatch)
	if err != nil {
		runResult = "error"
		slog.WarnContext(ctx, "media_cleanup_query_failed", "error", err)
		return
	}

	now := time.Now()
	for _, asset := range assets {
		claimed, err := s.repo.ClaimForCleanup(ctx, asset.ID, now)
		if err != nil {
			slog.WarnContext(ctx, "media_cleanup_claim_failed",
				"media_id", asset.ID,
				"error", err,
			)
			continue
		}
		if !claimed {
			continue
		}

		if err := s.deleteAssetObjects(ctx, asset); err != nil {
			slog.WarnContext(ctx, "media_cleanup_delete_failed",
				"media_id", asset.ID,
				"error", err,
			)
			continue
		}
		if err := s.repo.Delete(ctx, asset.ID); err != nil {
			slog.WarnContext(ctx, "media_cleanup_row_delete_failed",
				"media_id", asset.ID,
				"error", err,
			)
			continue
		}
		deleted++
	}
}

func (s *Service) bucketFor(purpose model.Purpose) string {
	if purpose == model.PurposeChat {
		return s.storage.PrivateBucket()
	}

	return s.storage.PublicBucket()
}

func (s *Service) deleteAssetObjects(ctx context.Context, asset model.Asset) error {
	if err := s.storage.Delete(ctx, asset.Bucket, asset.ObjectKey); err != nil {
		return err
	}
	if asset.ThumbKey == "" {
		return nil
	}
	if err := s.storage.Delete(ctx, asset.Bucket, asset.ThumbKey); err != nil {
		return err
	}

	return nil
}

func (s *Service) deleteObject(
	ctx context.Context,
	bucket string,
	key string,
	event string,
) {
	if err := s.storage.Delete(ctx, bucket, key); err != nil {
		slog.WarnContext(ctx, event, "key", key, "error", err)
	}
}

func resourcePurpose(resourceType string) (model.Purpose, bool, bool) {
	switch resourceType {
	case resourceTypePost:
		return model.PurposePost, false, true
	case resourceTypeChatMessage:
		return model.PurposeChat, true, true
	default:
		return "", false, false
	}
}

func sanitizeFileName(name string) string {
	name = strings.ReplaceAll(strings.TrimSpace(name), "\\", "/")
	name = path.Base(name)
	name = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return ""
	}

	const maxFileNameRunes = 200

	runes := []rune(name)
	if len(runes) <= maxFileNameRunes {
		return name
	}

	ext := path.Ext(name)
	extRunes := []rune(ext)
	baseRunes := []rune(strings.TrimSuffix(name, ext))
	maxBaseRunes := maxFileNameRunes - len(extRunes)
	if maxBaseRunes < 1 {
		return string(runes[:maxFileNameRunes])
	}
	if len(baseRunes) > maxBaseRunes {
		baseRunes = baseRunes[:maxBaseRunes]
	}

	return string(baseRunes) + ext
}

func documentExtension(fileName string) string {
	ext := strings.ToLower(path.Ext(fileName))
	if len(ext) < 2 || len(ext) > 16 {
		return ".bin"
	}

	for _, r := range ext[1:] {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			continue
		}
		return ".bin"
	}

	return ext
}

func documentContentType(contentType string) string {
	contentType = strings.TrimSpace(contentType)
	if contentType == "" || strings.ContainsAny(contentType, "\r\n") {
		return "application/octet-stream"
	}

	return contentType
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

func uploadResult(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, errs.ErrTooLarge):
		return "too_large"
	case errors.Is(err, errs.ErrUnsupportedType):
		return "unsupported_type"
	case errors.Is(err, errs.ErrInvalidImage):
		return "invalid_image"
	case errors.Is(err, errs.ErrImageTooLarge):
		return "image_too_large"
	case errors.Is(err, errs.ErrInvalidRequest):
		return "invalid_request"
	case errors.Is(err, errs.ErrStorage):
		return "storage"
	case errors.Is(err, errs.ErrForbidden):
		return "forbidden"
	case errors.Is(err, errs.ErrConflict):
		return "conflict"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	default:
		return "error"
	}
}

func imageProcessingErrorReason(err error) string {
	switch {
	case errors.Is(err, errs.ErrInvalidImage):
		return "invalid_image"
	case errors.Is(err, errs.ErrImageTooLarge):
		return "image_too_large"
	case errors.Is(err, errs.ErrUnsupportedType):
		return "unsupported_type"
	case errors.Is(err, errs.ErrInvalidRequest):
		return "invalid_request"
	default:
		return "error"
	}
}

func mapRepositoryError(err error, format string, args ...any) error {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return fmt.Errorf("%w: %s", errs.ErrMediaNotFound, fmt.Sprintf(format, args...))
	case errors.Is(err, repository.ErrConflict):
		return fmt.Errorf("%w: %s", errs.ErrConflict, fmt.Sprintf(format, args...))
	case errors.Is(err, repository.ErrForbidden):
		return fmt.Errorf("%w: %s", errs.ErrForbidden, fmt.Sprintf(format, args...))
	default:
		return fmt.Errorf("%s: %w", fmt.Sprintf(format, args...), err)
	}
}
