package profile

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
	"github.com/kkonst40/svc-profile/internal/domain/model"
	"github.com/kkonst40/svc-profile/internal/observability/audit"
	"github.com/kkonst40/svc-profile/internal/observability/metrics"
	"github.com/kkonst40/svc-profile/internal/service/avatar"
	"github.com/kkonst40/svc-profile/internal/service/storage"
)

type ProfileRepo interface {
	GetByID(ctx context.Context, userID uuid.UUID) (model.Profile, error)
	GetByLogin(ctx context.Context, login string) (model.Profile, error)
	GetByIDs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]model.Profile, error)
	GetByLogins(ctx context.Context, logins []string) (map[string]model.Profile, error)
	GetAvatarKeysByIDs(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]string, error)
	CreateIfNotExists(ctx context.Context, profile *model.Profile) (model.Profile, error)
	UpdateWithOutbox(
		ctx context.Context,
		userID uuid.UUID,
		nickname string,
		bio *string,
		birthDate *time.Time,
	) (model.Profile, error)
	ApplyLoginUpdateWithOutbox(
		ctx context.Context,
		userID uuid.UUID,
		login string,
		loginVersion int64,
	) error
	SetPhotoKeys(
		ctx context.Context,
		userID uuid.UUID,
		photoKey *string,
		photoThumbKey *string,
	) (model.Profile, error)
}

type UserResolver interface {
	GetUserByID(ctx context.Context, userID uuid.UUID) (model.UserInfo, error)
	GetUserByLogin(ctx context.Context, login string) (model.UserInfo, error)
	GetUsersByIDs(ctx context.Context, userIDs []uuid.UUID) ([]model.UserInfo, error)
	GetUsersByLogins(ctx context.Context, logins []string) ([]model.UserInfo, error)
}

type AvatarGenerator interface {
	Generate(data []byte) (avatar.Result, error)
}

type UpdateParams struct {
	Nickname  string
	Bio       *string
	BirthDate *time.Time
}

type Service struct {
	repo              ProfileRepo
	users             UserResolver
	photos            storage.PhotoStorage
	avatars           AvatarGenerator
	nicknameMaxLength int
	bioMaxLength      int
	photoMaxBytes     int64
}

func New(
	repo ProfileRepo,
	users UserResolver,
	photos storage.PhotoStorage,
	avatars AvatarGenerator,
	nicknameMaxLength int,
	bioMaxLength int,
	photoMaxBytes int64,
) *Service {
	return &Service{
		repo:              repo,
		users:             users,
		photos:            photos,
		avatars:           avatars,
		nicknameMaxLength: nicknameMaxLength,
		bioMaxLength:      bioMaxLength,
		photoMaxBytes:     photoMaxBytes,
	}
}

// GetMe returns the requester's profile, creating it lazily on first access.
// The login comes from the validated JWT, so no synchronous SSO call is
// required on the hot path.
func (s *Service) GetMe(ctx context.Context, userID uuid.UUID, login string) (model.Profile, error) {
	return s.ensureProfile(ctx, userID, login)
}

// GetByID returns a profile. If the user has never opened a profile, the
// login is resolved through svc-sso and the profile is created.
func (s *Service) GetByID(ctx context.Context, userID uuid.UUID) (model.Profile, error) {
	profile, err := s.repo.GetByID(ctx, userID)
	if err == nil {
		return s.withPhotoURL(profile), nil
	}
	if !errors.Is(err, errs.ErrProfileNotFound) {
		return model.Profile{}, fmt.Errorf("get profile %v: %w", userID, err)
	}

	user, err := s.users.GetUserByID(ctx, userID)
	if err != nil {
		return model.Profile{}, fmt.Errorf("resolve user %v: %w", userID, err)
	}

	return s.ensureProfileWithLoginVersion(ctx, user.ID, user.Login, user.LoginVersion)
}

func (s *Service) GetByLogin(ctx context.Context, login string) (model.Profile, error) {
	login = strings.TrimSpace(login)
	if login == "" {
		return model.Profile{}, fmt.Errorf("%w: login is empty", errs.ErrInvalidRequest)
	}

	profile, err := s.repo.GetByLogin(ctx, login)
	if err == nil {
		return s.withPhotoURL(profile), nil
	}
	if !errors.Is(err, errs.ErrProfileNotFound) {
		return model.Profile{}, fmt.Errorf("get profile by login: %w", err)
	}

	user, err := s.users.GetUserByLogin(ctx, login)
	if err != nil {
		return model.Profile{}, fmt.Errorf("resolve user by login: %w", err)
	}

	// The profile may still carry an older login copy. Apply the canonical
	// login (and publish PROFILE_UPDATED if it changed) before returning.
	if err := s.repo.ApplyLoginUpdateWithOutbox(
		ctx,
		user.ID,
		user.Login,
		user.LoginVersion,
	); err != nil {
		return model.Profile{}, fmt.Errorf("sync login for user %v: %w", user.ID, err)
	}

	profile, err = s.repo.GetByID(ctx, user.ID)
	if err != nil {
		return model.Profile{}, fmt.Errorf("get profile %v after login sync: %w", user.ID, err)
	}

	return s.withPhotoURL(profile), nil
}

// GetUsersByIDs resolves public identities for a batch of user IDs. Existing
// profiles are read locally; users without a profile are resolved through
// svc-sso and created lazily.
func (s *Service) GetUsersByIDs(
	ctx context.Context,
	userIDs []uuid.UUID,
) ([]model.UserInfo, error) {
	ids := uniqueUserIDs(userIDs)
	if len(ids) == 0 {
		return []model.UserInfo{}, nil
	}

	profiles, err := s.repo.GetByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("get profiles by ids: %w", err)
	}

	missing := make([]uuid.UUID, 0, len(ids)-len(profiles))
	for _, id := range ids {
		if _, ok := profiles[id]; !ok {
			missing = append(missing, id)
		}
	}

	if len(missing) > 0 {
		resolved, err := s.users.GetUsersByIDs(ctx, missing)
		if err != nil {
			return nil, fmt.Errorf("resolve users by ids: %w", err)
		}

		for _, user := range resolved {
			profile, err := s.ensureProfileWithLoginVersion(
				ctx,
				user.ID,
				user.Login,
				user.LoginVersion,
			)
			if err != nil {
				return nil, err
			}
			profiles[user.ID] = profile
		}
	}

	result := make([]model.UserInfo, 0, len(ids))
	for _, id := range ids {
		profile, ok := profiles[id]
		if !ok {
			continue
		}

		profile = s.withPhotoURL(profile)
		result = append(result, model.UserInfo{
			ID:        id,
			Login:     profile.Login,
			Nickname:  profile.Nickname,
			AvatarURL: profile.AvatarURL,
			Revision:  profile.Revision,
		})
	}

	return result, nil
}

// GetUsersByLogins resolves public identities for a batch of logins. It is
// used when chats are created by login, while nicknames still come from the
// profile store.
func (s *Service) GetUsersByLogins(
	ctx context.Context,
	logins []string,
) ([]model.UserInfo, error) {
	normalized := uniqueLogins(logins)
	if len(normalized) == 0 {
		return []model.UserInfo{}, nil
	}

	profiles, err := s.repo.GetByLogins(ctx, normalized)
	if err != nil {
		return nil, fmt.Errorf("get profiles by logins: %w", err)
	}

	byLogin := make(map[string]model.UserInfo, len(normalized))
	for login, profile := range profiles {
		profile = s.withPhotoURL(profile)
		byLogin[login] = model.UserInfo{
			ID:        profile.UserID,
			Login:     profile.Login,
			Nickname:  profile.Nickname,
			AvatarURL: profile.AvatarURL,
			Revision:  profile.Revision,
		}
	}

	missing := make([]string, 0, len(normalized)-len(profiles))
	for _, login := range normalized {
		if _, ok := profiles[login]; !ok {
			missing = append(missing, login)
		}
	}

	if len(missing) > 0 {
		resolved, err := s.users.GetUsersByLogins(ctx, missing)
		if err != nil {
			return nil, fmt.Errorf("resolve users by logins: %w", err)
		}

		for _, user := range resolved {
			if err := s.repo.ApplyLoginUpdateWithOutbox(
				ctx,
				user.ID,
				user.Login,
				user.LoginVersion,
			); err != nil {
				return nil, fmt.Errorf("apply login for user %v: %w", user.ID, err)
			}

			profile, err := s.repo.GetByID(ctx, user.ID)
			if err != nil {
				return nil, fmt.Errorf("get profile %v after login sync: %w", user.ID, err)
			}

			profile = s.withPhotoURL(profile)
			byLogin[user.Login] = model.UserInfo{
				ID:        user.ID,
				Login:     profile.Login,
				Nickname:  profile.Nickname,
				AvatarURL: profile.AvatarURL,
				Revision:  profile.Revision,
			}
		}
	}

	result := make([]model.UserInfo, 0, len(normalized))
	for _, login := range normalized {
		info, ok := byLogin[login]
		if !ok {
			continue
		}
		result = append(result, info)
	}

	return result, nil
}

// GetAvatar returns the public URL of the user's generated avatar. Unlike
// GetByID it never creates a profile and never calls svc-sso.
func (s *Service) GetAvatar(ctx context.Context, userID uuid.UUID) (string, error) {
	profile, err := s.repo.GetByID(ctx, userID)
	if err != nil {
		if errors.Is(err, errs.ErrProfileNotFound) {
			return "", errs.ErrAvatarNotFound
		}
		return "", fmt.Errorf("get avatar %v: %w", userID, err)
	}
	if profile.PhotoThumbKey == nil {
		return "", errs.ErrAvatarNotFound
	}

	return s.photos.PublicURL(*profile.PhotoThumbKey), nil
}

// GetAvatars resolves avatar URLs for a batch of users. The result preserves
// the order of the input and contains an empty URL for users without an
// avatar or without a profile.
func (s *Service) GetAvatars(
	ctx context.Context,
	userIDs []uuid.UUID,
) ([]model.Avatar, error) {
	uniqueIDs := make([]uuid.UUID, 0, len(userIDs))
	seen := make(map[uuid.UUID]struct{}, len(userIDs))
	for _, userID := range userIDs {
		if userID == uuid.Nil() {
			continue
		}
		if _, ok := seen[userID]; ok {
			continue
		}
		seen[userID] = struct{}{}
		uniqueIDs = append(uniqueIDs, userID)
	}
	if len(uniqueIDs) == 0 {
		return []model.Avatar{}, nil
	}

	keys, err := s.repo.GetAvatarKeysByIDs(ctx, uniqueIDs)
	if err != nil {
		return nil, fmt.Errorf("get avatar keys: %w", err)
	}

	avatars := make([]model.Avatar, 0, len(uniqueIDs))
	for _, userID := range uniqueIDs {
		avatar := model.Avatar{UserID: userID}
		if key, ok := keys[userID]; ok {
			avatar.AvatarURL = s.photos.PublicURL(key)
		}
		avatars = append(avatars, avatar)
	}

	return avatars, nil
}

func (s *Service) UpdateMe(
	ctx context.Context,
	userID uuid.UUID,
	login string,
	params UpdateParams,
) (model.Profile, error) {
	nickname := strings.TrimSpace(params.Nickname)
	if nickname == "" {
		return model.Profile{}, fmt.Errorf("%w: nickname must not be blank", errs.ErrInvalidRequest)
	}
	if len([]rune(nickname)) > s.nicknameMaxLength {
		return model.Profile{}, fmt.Errorf(
			"%w: nickname must be at most %d characters",
			errs.ErrInvalidRequest,
			s.nicknameMaxLength,
		)
	}

	bio := normalizeBio(params.Bio, s.bioMaxLength)
	if bio != nil && len([]rune(*bio)) > s.bioMaxLength {
		return model.Profile{}, fmt.Errorf(
			"%w: bio must be at most %d characters",
			errs.ErrInvalidRequest,
			s.bioMaxLength,
		)
	}

	if err := validateBirthDate(params.BirthDate); err != nil {
		return model.Profile{}, err
	}

	if _, err := s.ensureProfile(ctx, userID, login); err != nil {
		return model.Profile{}, err
	}

	profile, err := s.repo.UpdateWithOutbox(ctx, userID, nickname, bio, params.BirthDate)
	if err != nil {
		return model.Profile{}, fmt.Errorf("update profile %v: %w", userID, err)
	}

	audit.Success(ctx, "profile.updated", slog.String("actor_id", userID.String()))
	metrics.IncProfileUpdated()

	return s.withPhotoURL(profile), nil
}

func (s *Service) UploadPhoto(
	ctx context.Context,
	userID uuid.UUID,
	login string,
	data []byte,
	contentType string,
) (result model.Profile, err error) {
	defer func() {
		metrics.IncProfilePhotoUpload(photoUploadResult(err))
	}()

	if len(data) == 0 {
		return model.Profile{}, fmt.Errorf("%w: photo is empty", errs.ErrInvalidRequest)
	}
	if int64(len(data)) > s.photoMaxBytes {
		return model.Profile{}, fmt.Errorf(
			"%w: photo must be at most %d bytes",
			errs.ErrPhotoTooLarge,
			s.photoMaxBytes,
		)
	}

	ext, ok := allowedPhotoTypes[contentType]
	if !ok {
		return model.Profile{}, fmt.Errorf(
			"%w: allowed types are jpeg, png, webp and gif",
			errs.ErrUnsupportedPhotoType,
		)
	}

	thumb, err := s.avatars.Generate(data)
	if err != nil {
		if errors.Is(err, errs.ErrInvalidImage) || errors.Is(err, errs.ErrImageTooLarge) {
			return model.Profile{}, err
		}
		return model.Profile{}, fmt.Errorf("generate avatar: %w", err)
	}

	current, err := s.ensureProfile(ctx, userID, login)
	if err != nil {
		return model.Profile{}, err
	}

	photoID := uuid.NewV7().String()
	key := fmt.Sprintf("users/%s/%s%s", userID.String(), photoID, ext)
	thumbKey := fmt.Sprintf(
		"users/%s/%s_avatar%s",
		userID.String(),
		photoID,
		thumb.Ext,
	)

	if err := s.photos.Put(ctx, key, data, contentType); err != nil {
		return model.Profile{}, fmt.Errorf("%w: store photo: %w", errs.ErrExternalService, err)
	}
	if err := s.photos.Put(ctx, thumbKey, thumb.Data, thumb.ContentType); err != nil {
		s.deleteObject(ctx, userID, &key, "new_photo_cleanup_failed")
		return model.Profile{}, fmt.Errorf("%w: store avatar: %w", errs.ErrExternalService, err)
	}

	profile, err := s.repo.SetPhotoKeys(ctx, userID, &key, &thumbKey)
	if err != nil {
		s.deleteObject(ctx, userID, &key, "new_photo_cleanup_failed")
		s.deleteObject(ctx, userID, &thumbKey, "new_avatar_cleanup_failed")
		return model.Profile{}, fmt.Errorf("save photo keys: %w", err)
	}

	s.deleteObject(ctx, userID, current.PhotoKey, "old_photo_delete_failed")
	if current.PhotoThumbKey != nil && *current.PhotoThumbKey != thumbKey {
		s.deleteObject(ctx, userID, current.PhotoThumbKey, "old_avatar_delete_failed")
	}

	audit.Success(ctx, "profile.photo_uploaded", slog.String("actor_id", userID.String()))

	return s.withPhotoURL(profile), nil
}

func (s *Service) DeletePhoto(ctx context.Context, userID uuid.UUID, login string) error {
	current, err := s.ensureProfile(ctx, userID, login)
	if err != nil {
		return err
	}
	if current.PhotoKey == nil && current.PhotoThumbKey == nil {
		return nil
	}

	if _, err := s.repo.SetPhotoKeys(ctx, userID, nil, nil); err != nil {
		return fmt.Errorf("clear photo keys: %w", err)
	}

	s.deleteObject(ctx, userID, current.PhotoKey, "photo_delete_failed")
	s.deleteObject(ctx, userID, current.PhotoThumbKey, "avatar_delete_failed")

	audit.Success(ctx, "profile.photo_deleted", slog.String("actor_id", userID.String()))

	return nil
}

// UpdateLogin applies a LOGIN_UPDATE event from Kafka.
func (s *Service) UpdateLogin(
	ctx context.Context,
	userID uuid.UUID,
	login string,
	loginVersion int64,
) error {
	if err := s.repo.ApplyLoginUpdateWithOutbox(
		ctx,
		userID,
		login,
		loginVersion,
	); err != nil {
		return fmt.Errorf("update login of user %v: %w", userID, err)
	}

	return nil
}

func (s *Service) ensureProfile(
	ctx context.Context,
	userID uuid.UUID,
	login string,
) (model.Profile, error) {
	return s.ensureProfileWithLoginVersion(ctx, userID, login, 0)
}

func (s *Service) ensureProfileWithLoginVersion(
	ctx context.Context,
	userID uuid.UUID,
	login string,
	loginVersion int64,
) (model.Profile, error) {
	login = strings.TrimSpace(login)
	if userID == uuid.Nil() {
		return model.Profile{}, fmt.Errorf("%w: user ID is empty", errs.ErrInvalidRequest)
	}
	if login == "" {
		return model.Profile{}, fmt.Errorf("%w: login is empty", errs.ErrInvalidRequest)
	}

	profile, err := s.repo.CreateIfNotExists(ctx, &model.Profile{
		UserID:             userID,
		Login:              login,
		Nickname:           login,
		SourceLoginVersion: loginVersion,
	})
	if err != nil {
		return model.Profile{}, fmt.Errorf("ensure profile %v: %w", userID, err)
	}

	return s.withPhotoURL(profile), nil
}

func (s *Service) withPhotoURL(profile model.Profile) model.Profile {
	if profile.PhotoKey != nil {
		profile.PhotoURL = s.photos.PublicURL(*profile.PhotoKey)
	}
	if profile.PhotoThumbKey != nil {
		profile.AvatarURL = s.photos.PublicURL(*profile.PhotoThumbKey)
	}

	return profile
}

func (s *Service) deleteObject(
	ctx context.Context,
	userID uuid.UUID,
	key *string,
	logMessage string,
) {
	if key == nil {
		return
	}

	if err := s.photos.Delete(ctx, *key); err != nil {
		slog.Error(
			logMessage,
			"user_id", userID,
			"key", *key,
			"error", err,
		)
	}
}

func normalizeBio(bio *string, maxLength int) *string {
	if bio == nil {
		return nil
	}

	value := strings.TrimSpace(*bio)
	if value == "" {
		return nil
	}
	if len([]rune(value)) > maxLength {
		// Return the value as-is; UpdateMe reports the precise error.
		return &value
	}

	return &value
}

func validateBirthDate(birthDate *time.Time) error {
	if birthDate == nil {
		return nil
	}

	date := birthDate.UTC()
	now := time.Now().UTC()

	if date.After(now) {
		return fmt.Errorf("%w: birth date must not be in the future", errs.ErrInvalidRequest)
	}

	minDate := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	if date.Before(minDate) {
		return fmt.Errorf("%w: birth date is too old", errs.ErrInvalidRequest)
	}

	return nil
}

func uniqueUserIDs(userIDs []uuid.UUID) []uuid.UUID {
	result := make([]uuid.UUID, 0, len(userIDs))
	seen := make(map[uuid.UUID]struct{}, len(userIDs))
	for _, userID := range userIDs {
		if userID == uuid.Nil() {
			continue
		}
		if _, ok := seen[userID]; ok {
			continue
		}

		seen[userID] = struct{}{}
		result = append(result, userID)
	}

	return result
}

func uniqueLogins(logins []string) []string {
	result := make([]string, 0, len(logins))
	seen := make(map[string]struct{}, len(logins))
	for _, rawLogin := range logins {
		login := strings.TrimSpace(rawLogin)
		if login == "" {
			continue
		}
		if _, ok := seen[login]; ok {
			continue
		}

		seen[login] = struct{}{}
		result = append(result, login)
	}

	return result
}

var allowedPhotoTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

func photoUploadResult(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, errs.ErrPhotoTooLarge):
		return "too_large"
	case errors.Is(err, errs.ErrUnsupportedPhotoType):
		return "unsupported_type"
	case errors.Is(err, errs.ErrInvalidImage):
		return "invalid_image"
	case errors.Is(err, errs.ErrImageTooLarge):
		return "image_too_large"
	case errors.Is(err, errs.ErrInvalidRequest):
		return "invalid_request"
	case errors.Is(err, errs.ErrExternalService):
		return "external_service"
	default:
		return "error"
	}
}
