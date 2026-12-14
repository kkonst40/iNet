package profile

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
	"github.com/kkonst40/svc-profile/internal/domain/event"
	"github.com/kkonst40/svc-profile/internal/domain/model"
	"github.com/kkonst40/svc-profile/internal/service/avatar"
	"github.com/kkonst40/svc-profile/internal/service/storage"
)

func TestGetMeCreatesProfileLazily(t *testing.T) {
	repo := newFakeRepo()
	users := newFakeUsers()
	service := newTestService(repo, users, newFakeStorage())

	userID := uuid.NewV7()
	profile, err := service.GetMe(context.Background(), userID, "alice")
	if err != nil {
		t.Fatalf("GetMe() error = %v", err)
	}

	if profile.UserID != userID {
		t.Fatalf("UserID = %v, want %v", profile.UserID, userID)
	}
	if profile.Login != "alice" {
		t.Fatalf("Login = %q, want %q", profile.Login, "alice")
	}
	if profile.Nickname != "alice" {
		t.Fatalf("Nickname = %q, want login as default", profile.Nickname)
	}
	if profile.PhotoURL != "" {
		t.Fatalf("PhotoURL = %q, want empty", profile.PhotoURL)
	}
	if _, ok := repo.byID[userID]; !ok {
		t.Fatal("profile was not persisted")
	}
}

func TestGetByIDCreatesProfileFromSSO(t *testing.T) {
	repo := newFakeRepo()
	users := newFakeUsers()
	userID := uuid.NewV7()
	users.byID[userID] = model.UserInfo{ID: userID, Login: "bob"}
	service := newTestService(repo, users, newFakeStorage())

	profile, err := service.GetByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}

	if profile.Login != "bob" {
		t.Fatalf("Login = %q, want %q", profile.Login, "bob")
	}
}

func TestGetByLoginCreatesProfileFromSSO(t *testing.T) {
	repo := newFakeRepo()
	users := newFakeUsers()
	userID := uuid.NewV7()
	users.byLogin["carol"] = model.UserInfo{ID: userID, Login: "carol"}
	service := newTestService(repo, users, newFakeStorage())

	profile, err := service.GetByLogin(context.Background(), "carol")
	if err != nil {
		t.Fatalf("GetByLogin() error = %v", err)
	}

	if profile.UserID != userID {
		t.Fatalf("UserID = %v, want %v", profile.UserID, userID)
	}
	if profile.Login != "carol" {
		t.Fatalf("Login = %q, want %q", profile.Login, "carol")
	}
}

func TestGetUsersByIDsUsesProfilesAndCreatesMissing(t *testing.T) {
	repo := newFakeRepo()
	users := newFakeUsers()
	service := newTestService(repo, users, newFakeStorage())

	existingID := uuid.NewV7()
	missingID := uuid.NewV7()
	repo.byID[existingID] = model.Profile{
		UserID:   existingID,
		Login:    "alice",
		Nickname: "Alice",
	}
	users.byID[missingID] = model.UserInfo{ID: missingID, Login: "bob"}

	infos, err := service.GetUsersByIDs(context.Background(), []uuid.UUID{
		existingID,
		missingID,
		existingID,
	})
	if err != nil {
		t.Fatalf("GetUsersByIDs() error = %v", err)
	}

	if len(infos) != 2 {
		t.Fatalf("len(infos) = %d, want 2", len(infos))
	}
	if infos[0].ID != existingID || infos[0].Login != "alice" || infos[0].Nickname != "Alice" {
		t.Fatalf("unexpected first user: %+v", infos[0])
	}
	if infos[1].ID != missingID || infos[1].Login != "bob" || infos[1].Nickname != "bob" {
		t.Fatalf("unexpected second user: %+v", infos[1])
	}
	if _, ok := repo.byID[missingID]; !ok {
		t.Fatal("missing profile was not created")
	}
}

func TestGetUsersByLoginsResolvesMissingAndReturnsNicknames(t *testing.T) {
	repo := newFakeRepo()
	users := newFakeUsers()
	service := newTestService(repo, users, newFakeStorage())

	existingID := uuid.NewV7()
	missingID := uuid.NewV7()
	repo.byID[existingID] = model.Profile{
		UserID:   existingID,
		Login:    "alice",
		Nickname: "Alice",
	}
	users.byLogin["bob"] = model.UserInfo{ID: missingID, Login: "bob"}

	infos, err := service.GetUsersByLogins(context.Background(), []string{
		"alice",
		"bob",
		"unknown",
		"alice",
	})
	if err != nil {
		t.Fatalf("GetUsersByLogins() error = %v", err)
	}

	if len(infos) != 2 {
		t.Fatalf("len(infos) = %d, want 2", len(infos))
	}
	if infos[0].ID != existingID || infos[0].Nickname != "Alice" {
		t.Fatalf("unexpected first user: %+v", infos[0])
	}
	if infos[1].ID != missingID || infos[1].Login != "bob" || infos[1].Nickname != "bob" {
		t.Fatalf("unexpected second user: %+v", infos[1])
	}
}

func TestGetUsersByLoginsUpdatesStaleLoginCopy(t *testing.T) {
	repo := newFakeRepo()
	users := newFakeUsers()
	service := newTestService(repo, users, newFakeStorage())

	userID := uuid.NewV7()
	repo.byID[userID] = model.Profile{
		UserID:   userID,
		Login:    "old_login",
		Nickname: "Alice",
	}
	users.byLogin["new_login"] = model.UserInfo{ID: userID, Login: "new_login"}

	infos, err := service.GetUsersByLogins(context.Background(), []string{"new_login"})
	if err != nil {
		t.Fatalf("GetUsersByLogins() error = %v", err)
	}

	if len(infos) != 1 {
		t.Fatalf("len(infos) = %d, want 1", len(infos))
	}
	if infos[0].Login != "new_login" {
		t.Fatalf("Login = %q, want new_login", infos[0].Login)
	}
	if infos[0].Nickname != "Alice" {
		t.Fatalf("Nickname = %q, want Alice", infos[0].Nickname)
	}
	if repo.byID[userID].Login != "new_login" {
		t.Fatalf("stored login = %q, want new_login", repo.byID[userID].Login)
	}
}

func TestUpdateLoginAppliesNewerVersionAndEmitsEvent(t *testing.T) {
	repo := newFakeRepo()
	service := newTestService(repo, newFakeUsers(), newFakeStorage())
	userID := uuid.NewV7()

	if _, err := service.GetMe(context.Background(), userID, "old_login"); err != nil {
		t.Fatalf("GetMe() error = %v", err)
	}

	if err := service.UpdateLogin(context.Background(), userID, "new_login", 2); err != nil {
		t.Fatalf("UpdateLogin() error = %v", err)
	}

	profile, err := repo.GetByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if profile.Login != "new_login" {
		t.Fatalf("Login = %q, want new_login", profile.Login)
	}
	if profile.Revision != 1 {
		t.Fatalf("Revision = %d, want 1", profile.Revision)
	}
	if profile.SourceLoginVersion != 2 {
		t.Fatalf("SourceLoginVersion = %d, want 2", profile.SourceLoginVersion)
	}
	if len(repo.outbox) != 1 {
		t.Fatalf("outbox events = %d, want 1", len(repo.outbox))
	}

	var payload event.ProfileUpdatedPayload
	if err := repo.outbox[0].PayloadAs(&payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.Login != "new_login" || payload.Revision != 1 {
		t.Fatalf("payload = %+v", payload)
	}
}

func TestUpdateLoginIgnoresOlderVersion(t *testing.T) {
	repo := newFakeRepo()
	service := newTestService(repo, newFakeUsers(), newFakeStorage())
	userID := uuid.NewV7()

	repo.byID[userID] = model.Profile{
		UserID:             userID,
		Login:              "v5_login",
		Nickname:           "V5",
		Revision:           3,
		SourceLoginVersion: 5,
	}

	if err := service.UpdateLogin(context.Background(), userID, "v4_login", 4); err != nil {
		t.Fatalf("UpdateLogin() error = %v", err)
	}

	profile, err := repo.GetByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if profile.Login != "v5_login" || profile.Revision != 3 {
		t.Fatalf("profile was rolled back: %+v", profile)
	}
	if len(repo.outbox) != 0 {
		t.Fatalf("outbox events = %d, want 0", len(repo.outbox))
	}
}

func TestUpdateLoginCreatesMissingProfileAndEmitsEvent(t *testing.T) {
	repo := newFakeRepo()
	service := newTestService(repo, newFakeUsers(), newFakeStorage())
	userID := uuid.NewV7()

	if err := service.UpdateLogin(context.Background(), userID, "alice", 7); err != nil {
		t.Fatalf("UpdateLogin() error = %v", err)
	}

	profile, err := repo.GetByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if profile.Login != "alice" || profile.Nickname != "alice" {
		t.Fatalf("profile = %+v", profile)
	}
	if profile.Revision != 1 || profile.SourceLoginVersion != 7 {
		t.Fatalf("profile versions = %+v", profile)
	}
	if len(repo.outbox) != 1 {
		t.Fatalf("outbox events = %d, want 1", len(repo.outbox))
	}
}

func TestUpdateMeEmitsEventOnlyWhenNicknameChanges(t *testing.T) {
	repo := newFakeRepo()
	service := newTestService(repo, newFakeUsers(), newFakeStorage())
	userID := uuid.NewV7()

	if _, err := service.GetMe(context.Background(), userID, "alice"); err != nil {
		t.Fatalf("GetMe() error = %v", err)
	}

	if _, err := service.UpdateMe(context.Background(), userID, "alice", UpdateParams{
		Nickname: "Alice",
	}); err != nil {
		t.Fatalf("UpdateMe() error = %v", err)
	}
	if len(repo.outbox) != 1 {
		t.Fatalf("outbox events after nickname change = %d, want 1", len(repo.outbox))
	}

	bio := "Backend developer"
	if _, err := service.UpdateMe(context.Background(), userID, "alice", UpdateParams{
		Nickname: "Alice",
		Bio:      &bio,
	}); err != nil {
		t.Fatalf("UpdateMe() error = %v", err)
	}
	if len(repo.outbox) != 1 {
		t.Fatalf("outbox events after bio change = %d, want 1", len(repo.outbox))
	}
}

func TestGetAvatar(t *testing.T) {
	repo := newFakeRepo()
	service := newTestService(repo, newFakeUsers(), newFakeStorage())
	userID := uuid.NewV7()
	thumbKey := "users/" + userID.String() + "/photo_avatar.jpg"
	repo.byID[userID] = model.Profile{
		UserID:        userID,
		Login:         "alice",
		Nickname:      "alice",
		PhotoThumbKey: &thumbKey,
	}

	avatarURL, err := service.GetAvatar(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetAvatar() error = %v", err)
	}
	if avatarURL != "/media/"+thumbKey {
		t.Fatalf("avatar URL = %q, want /media/%s", avatarURL, thumbKey)
	}

	if _, err := service.GetAvatar(context.Background(), uuid.NewV7()); !errors.Is(err, errs.ErrAvatarNotFound) {
		t.Fatalf("GetAvatar() error = %v, want ErrAvatarNotFound", err)
	}
}

func TestGetAvatars(t *testing.T) {
	repo := newFakeRepo()
	service := newTestService(repo, newFakeUsers(), newFakeStorage())

	withAvatar := uuid.NewV7()
	withoutAvatar := uuid.NewV7()
	missing := uuid.NewV7()
	thumbKey := "users/" + withAvatar.String() + "/photo_avatar.png"

	repo.byID[withAvatar] = model.Profile{
		UserID:        withAvatar,
		Login:         "alice",
		Nickname:      "alice",
		PhotoThumbKey: &thumbKey,
	}
	repo.byID[withoutAvatar] = model.Profile{
		UserID:   withoutAvatar,
		Login:    "bob",
		Nickname: "bob",
	}

	avatars, err := service.GetAvatars(
		context.Background(),
		[]uuid.UUID{withAvatar, withoutAvatar, missing, withAvatar},
	)
	if err != nil {
		t.Fatalf("GetAvatars() error = %v", err)
	}
	if len(avatars) != 3 {
		t.Fatalf("len(avatars) = %d, want 3", len(avatars))
	}

	if avatars[0].UserID != withAvatar || avatars[0].AvatarURL != "/media/"+thumbKey {
		t.Fatalf("first avatar = %+v", avatars[0])
	}
	if avatars[1].UserID != withoutAvatar || avatars[1].AvatarURL != "" {
		t.Fatalf("second avatar = %+v", avatars[1])
	}
	if avatars[2].UserID != missing || avatars[2].AvatarURL != "" {
		t.Fatalf("third avatar = %+v", avatars[2])
	}
}

func TestUpdateMeValidatesNickname(t *testing.T) {
	service := newTestService(newFakeRepo(), newFakeUsers(), newFakeStorage())
	userID := uuid.NewV7()

	tests := []struct {
		name     string
		nickname string
	}{
		{name: "blank", nickname: "   "},
		{name: "too long", nickname: strings.Repeat("a", 11)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.UpdateMe(
				context.Background(),
				userID,
				"alice",
				UpdateParams{Nickname: tt.nickname},
			)
			if !errors.Is(err, errs.ErrInvalidRequest) {
				t.Fatalf("UpdateMe() error = %v, want ErrInvalidRequest", err)
			}
		})
	}
}

func TestUpdateMeTrimsAndClearsOptionalFields(t *testing.T) {
	repo := newFakeRepo()
	service := newTestService(repo, newFakeUsers(), newFakeStorage())
	userID := uuid.NewV7()
	bio := "hello"

	if _, err := service.UpdateMe(
		context.Background(),
		userID,
		"alice",
		UpdateParams{
			Nickname:  "  Alice  ",
			Bio:       &bio,
			BirthDate: datePtr(2000, time.January, 31),
		},
	); err != nil {
		t.Fatalf("UpdateMe() error = %v", err)
	}

	emptyBio := "   "
	profile, err := service.UpdateMe(
		context.Background(),
		userID,
		"alice",
		UpdateParams{
			Nickname: "Alice",
			Bio:      &emptyBio,
		},
	)
	if err != nil {
		t.Fatalf("UpdateMe() error = %v", err)
	}

	if profile.Nickname != "Alice" {
		t.Fatalf("Nickname = %q, want %q", profile.Nickname, "Alice")
	}
	if profile.Bio != nil {
		t.Fatalf("Bio = %v, want nil", *profile.Bio)
	}
	if profile.BirthDate != nil {
		t.Fatalf("BirthDate = %v, want nil", *profile.BirthDate)
	}
}

func TestUpdateMeRejectsFutureBirthDate(t *testing.T) {
	service := newTestService(newFakeRepo(), newFakeUsers(), newFakeStorage())
	future := time.Now().UTC().AddDate(1, 0, 0)

	_, err := service.UpdateMe(
		context.Background(),
		uuid.NewV7(),
		"alice",
		UpdateParams{
			Nickname:  "Alice",
			BirthDate: &future,
		},
	)
	if !errors.Is(err, errs.ErrInvalidRequest) {
		t.Fatalf("UpdateMe() error = %v, want ErrInvalidRequest", err)
	}
}

func TestUploadPhotoStoresObjectAndReplacesOldPhoto(t *testing.T) {
	repo := newFakeRepo()
	photos := newFakeStorage()
	service := newTestService(repo, newFakeUsers(), photos)
	userID := uuid.NewV7()

	first, err := service.UploadPhoto(
		context.Background(),
		userID,
		"alice",
		[]byte("first"),
		"image/png",
	)
	if err != nil {
		t.Fatalf("UploadPhoto() error = %v", err)
	}
	if first.PhotoKey == nil {
		t.Fatal("PhotoKey is nil after upload")
	}
	if first.PhotoThumbKey == nil {
		t.Fatal("PhotoThumbKey is nil after upload")
	}
	oldKey := *first.PhotoKey
	oldThumbKey := *first.PhotoThumbKey
	if first.PhotoURL != "/media/"+oldKey {
		t.Fatalf("PhotoURL = %q, want /media/%s", first.PhotoURL, oldKey)
	}
	if first.AvatarURL != "/media/"+oldThumbKey {
		t.Fatalf("AvatarURL = %q, want /media/%s", first.AvatarURL, oldThumbKey)
	}
	if len(repo.outbox) != 1 {
		t.Fatalf("outbox events = %d, want 1", len(repo.outbox))
	}
	var payload event.ProfileUpdatedPayload
	if err := repo.outbox[0].PayloadAs(&payload); err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	if payload.AvatarURL != "/media/"+oldThumbKey {
		t.Fatalf("payload avatar = %q, want /media/%s", payload.AvatarURL, oldThumbKey)
	}
	if _, ok := photos.objects[oldKey]; !ok {
		t.Fatalf("object %q was not stored", oldKey)
	}
	if _, ok := photos.objects[oldThumbKey]; !ok {
		t.Fatalf("avatar object %q was not stored", oldThumbKey)
	}

	second, err := service.UploadPhoto(
		context.Background(),
		userID,
		"alice",
		[]byte("second"),
		"image/jpeg",
	)
	if err != nil {
		t.Fatalf("UploadPhoto() error = %v", err)
	}
	if second.PhotoKey == nil || *second.PhotoKey == oldKey {
		t.Fatalf("PhotoKey was not replaced: %v", second.PhotoKey)
	}
	if second.PhotoThumbKey == nil || *second.PhotoThumbKey == oldThumbKey {
		t.Fatalf("PhotoThumbKey was not replaced: %v", second.PhotoThumbKey)
	}
	if !contains(photos.deleted, oldKey) {
		t.Fatalf("old photo %q was not deleted; deleted = %v", oldKey, photos.deleted)
	}
	if !contains(photos.deleted, oldThumbKey) {
		t.Fatalf("old avatar %q was not deleted; deleted = %v", oldThumbKey, photos.deleted)
	}
}

func TestUploadPhotoRejectsInvalidInput(t *testing.T) {
	service := newTestService(newFakeRepo(), newFakeUsers(), newFakeStorage())
	userID := uuid.NewV7()

	_, err := service.UploadPhoto(
		context.Background(),
		userID,
		"alice",
		[]byte("123456789"),
		"image/png",
	)
	if !errors.Is(err, errs.ErrPhotoTooLarge) {
		t.Fatalf("UploadPhoto() error = %v, want ErrPhotoTooLarge", err)
	}

	_, err = service.UploadPhoto(
		context.Background(),
		userID,
		"alice",
		[]byte("x"),
		"text/plain",
	)
	if !errors.Is(err, errs.ErrUnsupportedPhotoType) {
		t.Fatalf("UploadPhoto() error = %v, want ErrUnsupportedPhotoType", err)
	}
}

func TestUploadPhotoRejectsInvalidImageBeforePersisting(t *testing.T) {
	repo := newFakeRepo()
	photos := newFakeStorage()
	avatars := newFakeAvatarGenerator()
	avatars.err = errs.ErrInvalidImage
	service := newTestServiceWithAvatar(repo, newFakeUsers(), photos, avatars)
	userID := uuid.NewV7()

	_, err := service.UploadPhoto(
		context.Background(),
		userID,
		"alice",
		[]byte("bad"),
		"image/png",
	)
	if !errors.Is(err, errs.ErrInvalidImage) {
		t.Fatalf("UploadPhoto() error = %v, want ErrInvalidImage", err)
	}
	if _, ok := repo.byID[userID]; ok {
		t.Fatal("profile must not be created when avatar generation fails")
	}
	if len(photos.objects) != 0 {
		t.Fatalf("objects were stored: %v", photos.objects)
	}
}

func TestUploadPhotoCleansObjectsWhenDBUpdateFails(t *testing.T) {
	repo := newFakeRepo()
	repo.setPhotoKeysErr = errs.ErrDatabase
	photos := newFakeStorage()
	service := newTestService(repo, newFakeUsers(), photos)
	userID := uuid.NewV7()

	_, err := service.UploadPhoto(
		context.Background(),
		userID,
		"alice",
		[]byte("photo"),
		"image/png",
	)
	if err == nil {
		t.Fatal("UploadPhoto() error = nil, want database error")
	}
	if len(photos.objects) != 0 {
		t.Fatalf("new objects were not cleaned up: %v", photos.objects)
	}
	if len(photos.deleted) != 2 {
		t.Fatalf("deleted objects = %v, want original and avatar", photos.deleted)
	}

	stored, err := repo.GetByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if stored.PhotoKey != nil || stored.PhotoThumbKey != nil {
		t.Fatalf("photo keys must remain empty: %v / %v", stored.PhotoKey, stored.PhotoThumbKey)
	}
}

func TestDeletePhotoClearsKeyAndDeletesObject(t *testing.T) {
	repo := newFakeRepo()
	photos := newFakeStorage()
	service := newTestService(repo, newFakeUsers(), photos)
	userID := uuid.NewV7()

	profile, err := service.UploadPhoto(
		context.Background(),
		userID,
		"alice",
		[]byte("photo"),
		"image/png",
	)
	if err != nil {
		t.Fatalf("UploadPhoto() error = %v", err)
	}
	key := *profile.PhotoKey
	thumbKey := *profile.PhotoThumbKey

	if err := service.DeletePhoto(context.Background(), userID, "alice"); err != nil {
		t.Fatalf("DeletePhoto() error = %v", err)
	}

	stored, err := repo.GetByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if stored.PhotoKey != nil {
		t.Fatalf("PhotoKey = %v, want nil", *stored.PhotoKey)
	}
	if stored.PhotoThumbKey != nil {
		t.Fatalf("PhotoThumbKey = %v, want nil", *stored.PhotoThumbKey)
	}
	if !contains(photos.deleted, key) {
		t.Fatalf("photo %q was not deleted; deleted = %v", key, photos.deleted)
	}
	if !contains(photos.deleted, thumbKey) {
		t.Fatalf("avatar %q was not deleted; deleted = %v", thumbKey, photos.deleted)
	}
}

func TestUpdateLoginSynchronizesExistingProfile(t *testing.T) {
	repo := newFakeRepo()
	service := newTestService(repo, newFakeUsers(), newFakeStorage())
	userID := uuid.NewV7()

	if _, err := service.GetMe(context.Background(), userID, "old_login"); err != nil {
		t.Fatalf("GetMe() error = %v", err)
	}

	if err := service.UpdateLogin(context.Background(), userID, "new_login", 1); err != nil {
		t.Fatalf("UpdateLogin() error = %v", err)
	}

	profile, err := repo.GetByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if profile.Login != "new_login" {
		t.Fatalf("Login = %q, want %q", profile.Login, "new_login")
	}
	if profile.Revision != 1 {
		t.Fatalf("Revision = %d, want 1", profile.Revision)
	}
	if len(repo.outbox) != 1 {
		t.Fatalf("outbox events = %d, want 1", len(repo.outbox))
	}
}

func newTestService(repo ProfileRepo, users UserResolver, photos storage.PhotoStorage) *Service {
	return New(repo, users, photos, newFakeAvatarGenerator(), 10, 20, 8)
}

func newTestServiceWithAvatar(
	repo ProfileRepo,
	users UserResolver,
	photos storage.PhotoStorage,
	avatars AvatarGenerator,
) *Service {
	return New(repo, users, photos, avatars, 10, 20, 8)
}

type fakeRepo struct {
	byID            map[uuid.UUID]model.Profile
	outbox          []event.Envelope
	updateErr       error
	updateLoginErr  error
	setPhotoKeysErr error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{byID: make(map[uuid.UUID]model.Profile)}
}

func (r *fakeRepo) GetByID(_ context.Context, userID uuid.UUID) (model.Profile, error) {
	profile, ok := r.byID[userID]
	if !ok {
		return model.Profile{}, errs.ErrProfileNotFound
	}
	return profile, nil
}

func (r *fakeRepo) GetByLogin(_ context.Context, login string) (model.Profile, error) {
	for _, profile := range r.byID {
		if profile.Login == login {
			return profile, nil
		}
	}
	return model.Profile{}, errs.ErrProfileNotFound
}

func (r *fakeRepo) GetByIDs(
	_ context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]model.Profile, error) {
	result := make(map[uuid.UUID]model.Profile, len(userIDs))
	for _, userID := range userIDs {
		if profile, ok := r.byID[userID]; ok {
			result[userID] = profile
		}
	}
	return result, nil
}

func (r *fakeRepo) GetByLogins(
	_ context.Context,
	logins []string,
) (map[string]model.Profile, error) {
	result := make(map[string]model.Profile, len(logins))
	for _, login := range logins {
		if profile, ok := r.byLogin(login); ok {
			result[login] = profile
		}
	}
	return result, nil
}

func (r *fakeRepo) byLogin(login string) (model.Profile, bool) {
	for _, profile := range r.byID {
		if profile.Login == login {
			return profile, true
		}
	}
	return model.Profile{}, false
}

func (r *fakeRepo) GetAvatarKeysByIDs(
	_ context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]string, error) {
	result := make(map[uuid.UUID]string, len(userIDs))
	for _, userID := range userIDs {
		profile, ok := r.byID[userID]
		if ok && profile.PhotoThumbKey != nil {
			result[userID] = *profile.PhotoThumbKey
		}
	}
	return result, nil
}

func (r *fakeRepo) CreateIfNotExists(_ context.Context, profile *model.Profile) (model.Profile, error) {
	if existing, ok := r.byID[profile.UserID]; ok {
		return existing, nil
	}

	now := time.Now().UTC()
	created := *profile
	created.CreatedAt = now
	created.UpdatedAt = now
	r.byID[profile.UserID] = created

	return created, nil
}

func (r *fakeRepo) UpdateWithOutbox(
	_ context.Context,
	userID uuid.UUID,
	nickname string,
	bio *string,
	birthDate *time.Time,
) (model.Profile, error) {
	if r.updateErr != nil {
		return model.Profile{}, r.updateErr
	}

	profile, ok := r.byID[userID]
	if !ok {
		return model.Profile{}, errs.ErrProfileNotFound
	}

	nicknameChanged := profile.Nickname != nickname
	if nicknameChanged {
		profile.Revision++
	}
	profile.Nickname = nickname
	profile.Bio = bio
	profile.BirthDate = birthDate
	profile.UpdatedAt = time.Now().UTC()
	r.byID[userID] = profile

	if nicknameChanged {
		if err := r.enqueueProfileUpdated(profile); err != nil {
			return model.Profile{}, err
		}
	}

	return profile, nil
}

func (r *fakeRepo) SetPhotoKeys(
	_ context.Context,
	userID uuid.UUID,
	photoKey *string,
	photoThumbKey *string,
) (model.Profile, error) {
	if r.setPhotoKeysErr != nil {
		return model.Profile{}, r.setPhotoKeysErr
	}

	profile, ok := r.byID[userID]
	if !ok {
		return model.Profile{}, errs.ErrProfileNotFound
	}

	profile.PhotoKey = photoKey
	profile.PhotoThumbKey = photoThumbKey
	profile.Revision++
	profile.UpdatedAt = time.Now().UTC()
	r.byID[userID] = profile

	if err := r.enqueueProfileUpdated(profile); err != nil {
		return model.Profile{}, err
	}

	return profile, nil
}

func (r *fakeRepo) ApplyLoginUpdateWithOutbox(
	_ context.Context,
	userID uuid.UUID,
	login string,
	loginVersion int64,
) error {
	if r.updateLoginErr != nil {
		return r.updateLoginErr
	}

	profile, ok := r.byID[userID]
	if !ok {
		profile = model.Profile{
			UserID:             userID,
			Login:              login,
			Nickname:           login,
			Revision:           1,
			SourceLoginVersion: loginVersion,
		}
		r.byID[userID] = profile
		return r.enqueueProfileUpdated(profile)
	}

	if loginVersion == 0 && profile.SourceLoginVersion > 0 {
		return nil
	}
	if loginVersion > 0 && loginVersion <= profile.SourceLoginVersion {
		return nil
	}

	if profile.Login == login {
		profile.SourceLoginVersion = loginVersion
		profile.UpdatedAt = time.Now().UTC()
		r.byID[userID] = profile
		return nil
	}

	profile.Login = login
	profile.SourceLoginVersion = loginVersion
	profile.Revision++
	profile.UpdatedAt = time.Now().UTC()
	r.byID[userID] = profile

	return r.enqueueProfileUpdated(profile)
}

func (r *fakeRepo) enqueueProfileUpdated(profile model.Profile) error {
	avatarURL := ""
	if profile.PhotoThumbKey != nil {
		avatarURL = "/media/" + *profile.PhotoThumbKey
	}

	evt, err := event.NewProfileUpdated(
		profile.UserID,
		profile.Login,
		profile.Nickname,
		avatarURL,
		profile.Revision,
	)
	if err != nil {
		return err
	}
	r.outbox = append(r.outbox, evt)
	return nil
}

type fakeUsers struct {
	byID    map[uuid.UUID]model.UserInfo
	byLogin map[string]model.UserInfo
	err     error
}

func newFakeUsers() *fakeUsers {
	return &fakeUsers{
		byID:    make(map[uuid.UUID]model.UserInfo),
		byLogin: make(map[string]model.UserInfo),
	}
}

func (u *fakeUsers) GetUserByID(_ context.Context, userID uuid.UUID) (model.UserInfo, error) {
	if u.err != nil {
		return model.UserInfo{}, u.err
	}
	user, ok := u.byID[userID]
	if !ok {
		return model.UserInfo{}, errs.ErrUserNotFound
	}
	return user, nil
}

func (u *fakeUsers) GetUserByLogin(_ context.Context, login string) (model.UserInfo, error) {
	if u.err != nil {
		return model.UserInfo{}, u.err
	}
	user, ok := u.byLogin[login]
	if !ok {
		return model.UserInfo{}, errs.ErrUserNotFound
	}
	return user, nil
}

func (u *fakeUsers) GetUsersByIDs(
	_ context.Context,
	userIDs []uuid.UUID,
) ([]model.UserInfo, error) {
	if u.err != nil {
		return nil, u.err
	}

	result := make([]model.UserInfo, 0, len(userIDs))
	for _, userID := range userIDs {
		if user, ok := u.byID[userID]; ok {
			result = append(result, user)
		}
	}
	return result, nil
}

func (u *fakeUsers) GetUsersByLogins(
	_ context.Context,
	logins []string,
) ([]model.UserInfo, error) {
	if u.err != nil {
		return nil, u.err
	}

	result := make([]model.UserInfo, 0, len(logins))
	for _, login := range logins {
		if user, ok := u.byLogin[login]; ok {
			result = append(result, user)
		}
	}
	return result, nil
}

type fakeAvatarGenerator struct {
	result avatar.Result
	err    error
	calls  int
}

func newFakeAvatarGenerator() *fakeAvatarGenerator {
	return &fakeAvatarGenerator{
		result: avatar.Result{
			Data:        []byte("thumbnail"),
			ContentType: "image/jpeg",
			Ext:         ".jpg",
		},
	}
}

func (g *fakeAvatarGenerator) Generate(_ []byte) (avatar.Result, error) {
	g.calls++
	if g.err != nil {
		return avatar.Result{}, g.err
	}
	return g.result, nil
}

type fakeStorage struct {
	objects map[string][]byte
	deleted []string
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{objects: make(map[string][]byte)}
}

func (s *fakeStorage) Put(_ context.Context, key string, data []byte, _ string) error {
	s.objects[key] = append([]byte(nil), data...)
	return nil
}

func (s *fakeStorage) Delete(_ context.Context, key string) error {
	delete(s.objects, key)
	s.deleted = append(s.deleted, key)
	return nil
}

func (s *fakeStorage) Get(_ context.Context, key string) ([]byte, error) {
	data, ok := s.objects[key]
	if !ok {
		return nil, errors.New("object not found")
	}
	return append([]byte(nil), data...), nil
}

func (s *fakeStorage) PublicURL(key string) string {
	if key == "" {
		return ""
	}
	return "/media/" + key
}

func datePtr(year int, month time.Month, day int) *time.Time {
	value := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return &value
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
