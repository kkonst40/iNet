package profile

import (
	"context"
	"fmt"
	"net/http"
	"uuid"

	"github.com/kkonst40/svc-feed/internal/api/dto"
	"github.com/kkonst40/svc-feed/internal/api/handler"
	errs "github.com/kkonst40/svc-feed/internal/domain/errors"
	"github.com/kkonst40/svc-feed/internal/domain/model"
	"github.com/kkonst40/svc-feed/internal/service/auth"
)

type Handler struct {
	profileService ProfileService
}

type ProfileService interface {
	GetByID(ctx context.Context, userID, viewerID uuid.UUID) (model.UserProfile, error)
	GetByLogin(ctx context.Context, login string, viewerID uuid.UUID) (model.UserProfile, error)
}

func New(profileService ProfileService) *Handler {
	return &Handler{profileService: profileService}
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	viewerID := auth.GetUserID(ctx)

	userID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: user ID format", errs.ErrInvalidRequest))
		return
	}

	profile, err := h.profileService.GetByID(ctx, userID, viewerID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, profileToDTO(profile))
}

func (h *Handler) GetByLogin(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	viewerID := auth.GetUserID(ctx)

	profile, err := h.profileService.GetByLogin(ctx, r.URL.Query().Get("login"), viewerID)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, profileToDTO(profile))
}

func profileToDTO(profile model.UserProfile) dto.ProfileResponse {
	return dto.ProfileResponse{
		ID:             profile.ID,
		Login:          profile.Login,
		Nickname:       profile.Nickname,
		PostsCount:     profile.PostsCount,
		FollowersCount: profile.FollowersCount,
		FollowingCount: profile.FollowingCount,
		IsFollowing:    profile.IsFollowing,
		IsMe:           profile.IsMe,
	}
}
