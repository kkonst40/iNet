package subscription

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
	subscriptionService SubscriptionService
}

type SubscriptionService interface {
	Follow(ctx context.Context, followerID, followeeID uuid.UUID) error
	Unfollow(ctx context.Context, followerID, followeeID uuid.UUID) error
	ListFollowers(
		ctx context.Context,
		userID, from uuid.UUID,
		count int,
	) ([]model.UserSummary, *uuid.UUID, error)
	ListFollowing(
		ctx context.Context,
		userID, from uuid.UUID,
		count int,
	) ([]model.UserSummary, *uuid.UUID, error)
}

func New(subscriptionService SubscriptionService) *Handler {
	return &Handler{subscriptionService: subscriptionService}
}

func (h *Handler) Follow(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requesterID := auth.GetUserID(ctx)

	userID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: user ID format", errs.ErrInvalidRequest))
		return
	}

	if err := h.subscriptionService.Follow(ctx, requesterID, userID); err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Unfollow(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	requesterID := auth.GetUserID(ctx)

	userID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: user ID format", errs.ErrInvalidRequest))
		return
	}

	if err := h.subscriptionService.Unfollow(ctx, requesterID, userID); err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) GetFollowers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: user ID format", errs.ErrInvalidRequest))
		return
	}

	from, err := handler.ParseCursor(r, "from")
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: cursor format", errs.ErrInvalidRequest))
		return
	}

	users, nextCursor, err := h.subscriptionService.ListFollowers(
		ctx,
		userID,
		from,
		handler.ParsePageSize(r),
	)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, usersResponse(users, nextCursor))
}

func (h *Handler) GetFollowing(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	userID, err := uuid.Parse(r.PathValue("userId"))
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: user ID format", errs.ErrInvalidRequest))
		return
	}

	from, err := handler.ParseCursor(r, "from")
	if err != nil {
		handler.WriteError(ctx, w, fmt.Errorf("%w: cursor format", errs.ErrInvalidRequest))
		return
	}

	users, nextCursor, err := h.subscriptionService.ListFollowing(
		ctx,
		userID,
		from,
		handler.ParsePageSize(r),
	)
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, usersResponse(users, nextCursor))
}

func usersResponse(users []model.UserSummary, nextCursor *uuid.UUID) dto.UsersResponse {
	resp := dto.UsersResponse{
		Users:      make([]dto.UserResponse, 0, len(users)),
		NextCursor: nextCursor,
	}

	for _, user := range users {
		resp.Users = append(resp.Users, dto.UserResponse{
			ID:       user.ID,
			Login:    user.Login,
			Nickname: user.Nickname,
		})
	}

	return resp
}
