package profile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/kkonst40/svc-profile/internal/api/dto"
	"github.com/kkonst40/svc-profile/internal/api/handler"
	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
	"github.com/kkonst40/svc-profile/internal/domain/model"
	"github.com/kkonst40/svc-profile/internal/service/auth"
	profileservice "github.com/kkonst40/svc-profile/internal/service/profile"
)

const (
	multipartOverheadBytes int64 = 1 << 20
	maxAvatarBatchIDs            = 100
)

type Handler struct {
	profileService ProfileService
	validate       *handler.RequestValidator
	maxPhotoBytes  int64
}

type ProfileService interface {
	GetMe(ctx context.Context, userID uuid.UUID, login string) (model.Profile, error)
	GetByID(ctx context.Context, userID uuid.UUID) (model.Profile, error)
	GetByLogin(ctx context.Context, login string) (model.Profile, error)
	GetUsersByIDs(ctx context.Context, userIDs []uuid.UUID) ([]model.UserInfo, error)
	GetUsersByLogins(ctx context.Context, logins []string) ([]model.UserInfo, error)
	GetAvatar(ctx context.Context, userID uuid.UUID) (string, error)
	GetAvatars(ctx context.Context, userIDs []uuid.UUID) ([]model.Avatar, error)
	UpdateMe(
		ctx context.Context,
		userID uuid.UUID,
		login string,
		params profileservice.UpdateParams,
	) (model.Profile, error)
	UploadPhoto(
		ctx context.Context,
		userID uuid.UUID,
		login string,
		data []byte,
		contentType string,
	) (model.Profile, error)
	DeletePhoto(ctx context.Context, userID uuid.UUID, login string) error
}

func New(
	profileService ProfileService,
	validate *handler.RequestValidator,
	maxPhotoBytes int64,
) *Handler {
	return &Handler{
		profileService: profileService,
		validate:       validate,
		maxPhotoBytes:  maxPhotoBytes,
	}
}

func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	profile, err := h.profileService.GetMe(ctx, auth.GetUserID(ctx), auth.GetLogin(ctx))
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, profileToDTO(profile))
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: user ID format", errs.ErrInvalidRequest))
		return
	}

	profile, err := h.profileService.GetByID(ctx, userID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, profileToDTO(profile))
}

func (h *Handler) GetByLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	login := strings.TrimSpace(r.URL.Query().Get("login"))
	if login == "" {
		handler.WriteError(ctx, w, fmt.Errorf("%w: query parameter 'login' is required", errs.ErrInvalidRequest))
		return
	}

	profile, err := h.profileService.GetByLogin(ctx, login)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, profileToDTO(profile))
}

func (h *Handler) GetAvatar(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: user ID format", errs.ErrInvalidRequest))
		return
	}

	avatarURL, err := h.profileService.GetAvatar(ctx, userID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	// The URL is stable but its target changes when the user uploads a new
	// photo, so browsers must revalidate the redirect.
	w.Header().Set("Cache-Control", "no-cache")
	http.Redirect(w, r, avatarURL, http.StatusFound)
}

func (h *Handler) GetAvatars(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userIDs, err := parseAvatarIDs(r)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	avatars, err := h.profileService.GetAvatars(ctx, userIDs)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	resp := dto.AvatarsResponse{
		Avatars: make([]dto.AvatarResponse, 0, len(avatars)),
	}
	for _, avatar := range avatars {
		item := dto.AvatarResponse{UserID: avatar.UserID}
		if avatar.AvatarURL != "" {
			url := avatar.AvatarURL
			item.AvatarURL = &url
		}
		resp.Avatars = append(resp.Avatars, item)
	}

	handler.WriteJSON(ctx, w, http.StatusOK, resp)
}

func (h *Handler) UpdateMe(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	var req dto.UpdateProfileRequest
	if err := handler.BindJSON(w, r, &req, h.validate); err != nil {
		handler.WriteError(ctx, w, handler.HandleValidationErr(err))
		return
	}

	birthDate, err := parseBirthDate(req.BirthDate)
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: birth_date: %w", errs.ErrInvalidRequest, err))
		return
	}

	bio := req.Bio
	profile, err := h.profileService.UpdateMe(
		ctx,
		auth.GetUserID(ctx),
		auth.GetLogin(ctx),
		profileservice.UpdateParams{
			Nickname:  req.Nickname,
			Bio:       &bio,
			BirthDate: birthDate,
		},
	)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, profileToDTO(profile))
}

func (h *Handler) UploadPhoto(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	maxBodyBytes := h.maxPhotoBytes + multipartOverheadBytes
	if r.ContentLength > maxBodyBytes {
		handler.WriteError(ctx, w, errs.ErrPhotoTooLarge)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)

	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			handler.WriteError(ctx, w, errs.ErrPhotoTooLarge)
			return
		}
		handler.WriteError(ctx, w, fmt.Errorf("%w: invalid multipart body", errs.ErrInvalidRequest))
		return
	}
	if r.MultipartForm != nil {
		defer func() {
			_ = r.MultipartForm.RemoveAll()
		}()
	}

	file, _, err := r.FormFile("photo")
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: multipart field 'photo' is required", errs.ErrInvalidRequest))
		return
	}
	defer func() {
		_ = file.Close()
	}()

	data, err := io.ReadAll(io.LimitReader(file, h.maxPhotoBytes+1))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: read photo", errs.ErrInvalidRequest))
		return
	}
	if int64(len(data)) > h.maxPhotoBytes {
		handler.WriteError(ctx, w, errs.ErrPhotoTooLarge)
		return
	}
	if len(data) == 0 {
		handler.WriteError(ctx, w, fmt.Errorf("%w: photo is empty", errs.ErrInvalidRequest))
		return
	}

	contentType := http.DetectContentType(data)

	profile, err := h.profileService.UploadPhoto(
		ctx,
		auth.GetUserID(ctx),
		auth.GetLogin(ctx),
		data,
		contentType,
	)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, profileToDTO(profile))
}

func (h *Handler) DeletePhoto(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if err := h.profileService.DeletePhoto(ctx, auth.GetUserID(ctx), auth.GetLogin(ctx)); err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func parseAvatarIDs(r *http.Request) ([]uuid.UUID, error) {
	rawValues := r.URL.Query()["ids"]
	if len(rawValues) == 0 {
		return nil, fmt.Errorf("%w: query parameter 'ids' is required", errs.ErrInvalidRequest)
	}

	ids := make([]uuid.UUID, 0, len(rawValues))
	seen := make(map[uuid.UUID]struct{}, len(rawValues))

	for _, rawValue := range rawValues {
		for _, part := range strings.Split(rawValue, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}

			userID, err := uuid.Parse(part)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid user ID %q", errs.ErrInvalidRequest, part)
			}
			if _, ok := seen[userID]; ok {
				continue
			}

			seen[userID] = struct{}{}
			ids = append(ids, userID)
		}
	}

	if len(ids) == 0 {
		return nil, fmt.Errorf("%w: query parameter 'ids' is empty", errs.ErrInvalidRequest)
	}
	if len(ids) > maxAvatarBatchIDs {
		return nil, fmt.Errorf(
			"%w: at most %d user IDs are allowed",
			errs.ErrInvalidRequest,
			maxAvatarBatchIDs,
		)
	}

	return ids, nil
}

func profileToDTO(profile model.Profile) dto.ProfileResponse {
	resp := dto.ProfileResponse{
		ID:        profile.UserID,
		Login:     profile.Login,
		Nickname:  profile.Nickname,
		Bio:       profile.Bio,
		CreatedAt: profile.CreatedAt,
		UpdatedAt: profile.UpdatedAt,
	}

	if profile.PhotoURL != "" {
		photoURL := profile.PhotoURL
		resp.PhotoURL = &photoURL
	}
	if profile.AvatarURL != "" {
		avatarURL := profile.AvatarURL
		resp.AvatarURL = &avatarURL
	}

	if profile.BirthDate != nil {
		birthDate := profile.BirthDate.UTC().Format("2006-01-02")
		resp.BirthDate = &birthDate
	}

	return resp
}

func parseBirthDate(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}

	date, err := time.ParseInLocation("2006-01-02", value, time.UTC)
	if err != nil {
		return nil, fmt.Errorf("expected format YYYY-MM-DD")
	}

	return &date, nil
}
