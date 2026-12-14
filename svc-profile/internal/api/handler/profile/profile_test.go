package profile

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	apihandler "github.com/kkonst40/svc-profile/internal/api/handler"
	"github.com/kkonst40/svc-profile/internal/domain/model"
	"github.com/kkonst40/svc-profile/internal/service/auth"
	profileservice "github.com/kkonst40/svc-profile/internal/service/profile"
)

func TestUpdateMeParsesBirthDateAndMapsResponse(t *testing.T) {
	service := &fakeService{
		updateProfile: model.Profile{
			UserID:    uuid.NewV7(),
			Login:     "alice",
			Nickname:  "Alice",
			PhotoURL:  "/media/users/x.png",
			AvatarURL: "/media/users/x_avatar.jpg",
			BirthDate: datePtr(2000, time.January, 31),
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		},
	}
	handler := newTestHandler(service, 1024)

	req := httptest.NewRequest(
		http.MethodPut,
		"/me",
		strings.NewReader(`{"nickname":"Alice","bio":"hi","birth_date":"2000-01-31"}`),
	)
	req = req.WithContext(auth.ContextWithUser(req.Context(), uuid.NewV7(), "alice"))
	rec := httptest.NewRecorder()

	handler.UpdateMe(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if service.updateParams.BirthDate == nil {
		t.Fatal("birth date was not passed to the service")
	}
	if got := service.updateParams.BirthDate.Format("2006-01-02"); got != "2000-01-31" {
		t.Fatalf("birth date = %q, want 2000-01-31", got)
	}
	if service.updateParams.Nickname != "Alice" {
		t.Fatalf("nickname = %q, want Alice", service.updateParams.Nickname)
	}

	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["birth_date"] != "2000-01-31" {
		t.Fatalf("response birth_date = %v", resp["birth_date"])
	}
	if resp["photo_url"] != "/media/users/x.png" {
		t.Fatalf("response photo_url = %v", resp["photo_url"])
	}
	if resp["avatar_url"] != "/media/users/x_avatar.jpg" {
		t.Fatalf("response avatar_url = %v", resp["avatar_url"])
	}
}

func TestGetAvatarRedirects(t *testing.T) {
	service := &fakeService{
		getAvatarURL: "/media/users/avatar.jpg",
	}
	handler := newTestHandler(service, 1024)
	userID := uuid.NewV7()

	req := httptest.NewRequest(http.MethodGet, "/profiles/"+userID.String()+"/avatar", nil)
	req.SetPathValue("userId", userID.String())
	rec := httptest.NewRecorder()

	handler.GetAvatar(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusFound)
	}
	if location := rec.Header().Get("Location"); location != "/media/users/avatar.jpg" {
		t.Fatalf("Location = %q, want /media/users/avatar.jpg", location)
	}
}

func TestGetAvatars(t *testing.T) {
	withAvatar := uuid.NewV7()
	withoutAvatar := uuid.NewV7()
	avatarURL := "/media/users/avatar.jpg"
	service := &fakeService{
		avatars: []model.Avatar{
			{UserID: withAvatar, AvatarURL: avatarURL},
			{UserID: withoutAvatar},
		},
	}
	handler := newTestHandler(service, 1024)

	req := httptest.NewRequest(
		http.MethodGet,
		"/avatars?ids="+withAvatar.String()+","+withoutAvatar.String(),
		nil,
	)
	req = req.WithContext(auth.ContextWithUser(req.Context(), uuid.NewV7(), "viewer"))
	rec := httptest.NewRecorder()

	handler.GetAvatars(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var resp struct {
		Avatars []struct {
			UserID    uuid.UUID `json:"user_id"`
			AvatarURL *string   `json:"avatar_url"`
		} `json:"avatars"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(resp.Avatars) != 2 {
		t.Fatalf("len(avatars) = %d, want 2", len(resp.Avatars))
	}
	if resp.Avatars[0].AvatarURL == nil || *resp.Avatars[0].AvatarURL != avatarURL {
		t.Fatalf("first avatar_url = %v", resp.Avatars[0].AvatarURL)
	}
	if resp.Avatars[1].AvatarURL != nil {
		t.Fatalf("second avatar_url = %v, want null", *resp.Avatars[1].AvatarURL)
	}
}

func TestGetAvatarsRejectsInvalidIDs(t *testing.T) {
	handler := newTestHandler(&fakeService{}, 1024)

	req := httptest.NewRequest(http.MethodGet, "/avatars?ids=not-a-uuid", nil)
	rec := httptest.NewRecorder()

	handler.GetAvatars(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestUpdateMeRejectsInvalidBirthDate(t *testing.T) {
	handler := newTestHandler(&fakeService{}, 1024)

	req := httptest.NewRequest(
		http.MethodPut,
		"/me",
		strings.NewReader(`{"nickname":"Alice","birth_date":"31.01.2000"}`),
	)
	req = req.WithContext(auth.ContextWithUser(req.Context(), uuid.NewV7(), "alice"))
	rec := httptest.NewRecorder()

	handler.UpdateMe(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestUploadPhotoValidatesAndPassesPhoto(t *testing.T) {
	service := &fakeService{
		uploadProfile: model.Profile{
			UserID:   uuid.NewV7(),
			Login:    "alice",
			Nickname: "Alice",
			PhotoURL: "/media/users/photo.png",
		},
	}
	handler := newTestHandler(service, 1024)

	body, contentType := multipartBody(t, "photo", "avatar.png", pngBytes())
	req := httptest.NewRequest(http.MethodPost, "/me/photo", body)
	req.Header.Set("Content-Type", contentType)
	req = req.WithContext(auth.ContextWithUser(req.Context(), uuid.NewV7(), "alice"))
	rec := httptest.NewRecorder()

	handler.UploadPhoto(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if service.uploadContentType != "image/png" {
		t.Fatalf("content type = %q, want image/png", service.uploadContentType)
	}
	if !bytes.Equal(service.uploadData, pngBytes()) {
		t.Fatal("photo bytes were not passed to the service")
	}
}

func TestUploadPhotoRejectsOversizedFile(t *testing.T) {
	handler := newTestHandler(&fakeService{}, 4)

	body, contentType := multipartBody(t, "photo", "avatar.png", pngBytes())
	req := httptest.NewRequest(http.MethodPost, "/me/photo", body)
	req.Header.Set("Content-Type", contentType)
	req = req.WithContext(auth.ContextWithUser(req.Context(), uuid.NewV7(), "alice"))
	rec := httptest.NewRecorder()

	handler.UploadPhoto(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusRequestEntityTooLarge, rec.Body.String())
	}
}

func TestDeletePhotoReturnsNoContent(t *testing.T) {
	service := &fakeService{}
	handler := newTestHandler(service, 1024)

	req := httptest.NewRequest(http.MethodDelete, "/me/photo", nil)
	req = req.WithContext(auth.ContextWithUser(req.Context(), uuid.NewV7(), "alice"))
	rec := httptest.NewRecorder()

	handler.DeletePhoto(rec, req)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if !service.photoDeleted {
		t.Fatal("service was not asked to delete the photo")
	}
}

func newTestHandler(service ProfileService, maxPhotoBytes int64) *Handler {
	return New(service, apihandler.NewValidatorWithMaxBodyBytes(1<<20), maxPhotoBytes)
}

func multipartBody(t *testing.T, field, filename string, data []byte) (*bytes.Buffer, string) {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	part, err := writer.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	return body, writer.FormDataContentType()
}

func pngBytes() []byte {
	return append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 64)...)
}

func datePtr(year int, month time.Month, day int) *time.Time {
	value := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return &value
}

type fakeService struct {
	getMeProfile      model.Profile
	updateProfile     model.Profile
	uploadProfile     model.Profile
	getAvatarURL      string
	avatars           []model.Avatar
	users             []model.UserInfo
	updateParams      profileservice.UpdateParams
	uploadData        []byte
	uploadContentType string
	photoDeleted      bool
	err               error
}

func (s *fakeService) GetMe(_ context.Context, _ uuid.UUID, _ string) (model.Profile, error) {
	return s.getMeProfile, s.err
}

func (s *fakeService) GetByID(_ context.Context, _ uuid.UUID) (model.Profile, error) {
	return s.getMeProfile, s.err
}

func (s *fakeService) GetByLogin(_ context.Context, _ string) (model.Profile, error) {
	return s.getMeProfile, s.err
}

func (s *fakeService) GetUsersByIDs(_ context.Context, _ []uuid.UUID) ([]model.UserInfo, error) {
	return s.users, s.err
}

func (s *fakeService) GetUsersByLogins(_ context.Context, _ []string) ([]model.UserInfo, error) {
	return s.users, s.err
}

func (s *fakeService) GetAvatar(_ context.Context, _ uuid.UUID) (string, error) {
	return s.getAvatarURL, s.err
}

func (s *fakeService) GetAvatars(_ context.Context, _ []uuid.UUID) ([]model.Avatar, error) {
	return s.avatars, s.err
}

func (s *fakeService) UpdateMe(
	_ context.Context,
	_ uuid.UUID,
	_ string,
	params profileservice.UpdateParams,
) (model.Profile, error) {
	s.updateParams = params
	return s.updateProfile, s.err
}

func (s *fakeService) UploadPhoto(
	_ context.Context,
	_ uuid.UUID,
	_ string,
	data []byte,
	contentType string,
) (model.Profile, error) {
	s.uploadData = data
	s.uploadContentType = contentType
	return s.uploadProfile, s.err
}

func (s *fakeService) DeletePhoto(_ context.Context, _ uuid.UUID, _ string) error {
	s.photoDeleted = true
	return s.err
}
