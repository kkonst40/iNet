package login

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"uuid"

	errs "github.com/kkonst40/svc-feed/internal/domain/errors"
	"github.com/kkonst40/svc-feed/internal/domain/model"
)

type ProfileClient interface {
	GetUsersByIDs(ctx context.Context, userIDs []uuid.UUID) ([]model.UserInfo, error)
	GetUsersByLogins(ctx context.Context, userLogins []string) ([]model.UserInfo, error)
}

type UserInfoCache interface {
	GetUserInfos(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]model.UserInfo, error)
	UpsertUserInfos(ctx context.Context, infos map[uuid.UUID]model.UserInfo) error
}

type Resolver struct {
	profileClient ProfileClient
	userInfoCache UserInfoCache
}

func NewResolver(profileClient ProfileClient, userInfoCache UserInfoCache) *Resolver {
	return &Resolver{
		profileClient: profileClient,
		userInfoCache: userInfoCache,
	}
}

func (r *Resolver) Exist(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]struct{}, error) {
	infos, err := r.GetUserInfos(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	result := make(map[uuid.UUID]struct{}, len(infos))
	for id := range infos {
		result[id] = struct{}{}
	}

	return result, nil
}

func (r *Resolver) GetUserInfos(
	ctx context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]model.UserInfo, error) {
	userIDs = unique(userIDs)
	result := make(map[uuid.UUID]model.UserInfo, len(userIDs))

	if r.userInfoCache == nil {
		return r.fetchUserInfos(ctx, userIDs)
	}

	cachedInfos, err := r.userInfoCache.GetUserInfos(ctx, userIDs)
	if err != nil {
		slog.WarnContext(ctx, "user_info_cache_get_failed", "error", err)
		cachedInfos = map[uuid.UUID]model.UserInfo{}
	}

	slog.DebugContext(ctx, "user_infos_cache_hit", "count", len(cachedInfos))
	maps.Copy(result, cachedInfos)

	missingIDs := make([]uuid.UUID, 0, len(userIDs))
	for _, id := range userIDs {
		if _, ok := cachedInfos[id]; !ok {
			missingIDs = append(missingIDs, id)
		}
	}

	if len(missingIDs) == 0 {
		return result, nil
	}

	fetched, err := r.fetchUserInfos(ctx, missingIDs)
	if err != nil {
		return nil, err
	}

	toCache := make(map[uuid.UUID]model.UserInfo, len(fetched))
	for id, info := range fetched {
		result[id] = info
		toCache[id] = info
	}

	if err := r.userInfoCache.UpsertUserInfos(ctx, toCache); err != nil {
		slog.WarnContext(ctx, "user_info_cache_set_failed", "error", err)
	}

	return result, nil
}

func (r *Resolver) fetchUserInfos(
	ctx context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]model.UserInfo, error) {
	result := make(map[uuid.UUID]model.UserInfo, len(userIDs))

	userInfos, err := r.profileClient.GetUsersByIDs(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: profile service (GetUsersByIDs): %w", errs.ErrExternalService, err)
	}

	for _, userInfo := range userInfos {
		result[userInfo.ID] = userInfo
	}

	return result, nil
}

func (r *Resolver) GetLogins(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]string, error) {
	infos, err := r.GetUserInfos(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	result := make(map[uuid.UUID]string, len(infos))
	for id, info := range infos {
		result[id] = info.Login
	}

	return result, nil
}

func (r *Resolver) GetIDs(ctx context.Context, userLogins []string) (map[string]uuid.UUID, error) {
	userLogins = unique(userLogins)
	result := make(map[string]uuid.UUID, len(userLogins))

	userInfos, err := r.profileClient.GetUsersByLogins(ctx, userLogins)
	if err != nil {
		return nil, fmt.Errorf("%w: profile service (GetUsersByLogins): %w", errs.ErrExternalService, err)
	}

	for _, userInfo := range userInfos {
		result[userInfo.Login] = userInfo.ID
	}

	return result, nil
}

func (r *Resolver) GetUserByID(ctx context.Context, userID uuid.UUID) (model.UserInfo, error) {
	infos, err := r.GetUserInfos(ctx, []uuid.UUID{userID})
	if err != nil {
		return model.UserInfo{}, err
	}

	info, ok := infos[userID]
	if !ok {
		return model.UserInfo{}, fmt.Errorf("%w: id %v", errs.ErrUserNotFound, userID)
	}

	return info, nil
}

func (r *Resolver) GetUserByLogin(ctx context.Context, userLogin string) (model.UserInfo, error) {
	userLogin = strings.TrimSpace(userLogin)
	if userLogin == "" {
		return model.UserInfo{}, fmt.Errorf("%w: empty login", errs.ErrInvalidRequest)
	}

	users, err := r.profileClient.GetUsersByLogins(ctx, []string{userLogin})
	if err != nil {
		return model.UserInfo{}, fmt.Errorf(
			"%w: profile service (GetUsersByLogins): %w",
			errs.ErrExternalService,
			err,
		)
	}
	if len(users) == 0 {
		return model.UserInfo{}, fmt.Errorf("%w: login %s", errs.ErrUserNotFound, userLogin)
	}

	info := users[0]
	if r.userInfoCache != nil {
		if err := r.userInfoCache.UpsertUserInfos(ctx, map[uuid.UUID]model.UserInfo{
			info.ID: info,
		}); err != nil {
			slog.WarnContext(ctx, "user_info_cache_set_failed", "error", err)
		}
	}

	return info, nil
}

func unique[T comparable](values []T) []T {
	seen := make(map[T]struct{}, len(values))
	result := make([]T, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}

	return result
}
