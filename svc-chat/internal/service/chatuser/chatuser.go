package chatuser

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"strings"
	"uuid"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/observability/audit"
	"github.com/kkonst40/svc-chat/internal/repository"
)

const (
	maxChatUsers   = 100
	maxUsersPerAdd = 50
)

type Service struct {
	chatUserRepository ChatUserRepository
	chatRepository     ChatRepository
	dispatcher         Dispatcher
	profileClient      ProfileClient
	userInfoCache      UserInfoCache
}

type UserInfoCache interface {
	GetUserInfos(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]model.UserInfo, error)
	UpsertUserInfos(ctx context.Context, infos map[uuid.UUID]model.UserInfo) error
}

type ChatUserRepository interface {
	GetChatUser(ctx context.Context, chatID, userID uuid.UUID) (model.ChatUser, error)
	GetChatUsers(ctx context.Context, chatID uuid.UUID) ([]model.ChatUser, error)
	GetChatUserIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error)
	GetPersonalChatsInterlocutors(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
	AddChatUsers(ctx context.Context, chatID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error)
	DeleteChatUser(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) error
	UpdateChatUserRole(ctx context.Context, chatID, userID uuid.UUID, newRole model.Role) error
	UserInChat(ctx context.Context, chatID, userID uuid.UUID) (bool, error)
}

type ChatRepository interface {
	GetChat(ctx context.Context, chatID uuid.UUID) (model.Chat, error)
}

type ProfileClient interface {
	GetUsersByIDs(ctx context.Context, userIDs []uuid.UUID) ([]model.UserInfo, error)
	GetUsersByLogins(ctx context.Context, userLogins []string) ([]model.UserInfo, error)
}

type Dispatcher interface {
	Publish(e event.Event, userIDs ...uuid.UUID)
}

func New(
	chatUserRepository ChatUserRepository,
	chatRepository ChatRepository,
	dispatcher Dispatcher,
	profileClient ProfileClient,
	userInfoCache UserInfoCache,
) *Service {
	return &Service{
		chatUserRepository: chatUserRepository,
		chatRepository:     chatRepository,
		dispatcher:         dispatcher,
		profileClient:      profileClient,
		userInfoCache:      userInfoCache,
	}
}

func (s *Service) GetChatUser(ctx context.Context, chatID, userID uuid.UUID) (model.ChatUser, error) {
	return s.chatUserRepository.GetChatUser(ctx, chatID, userID)
}

func (s *Service) GetChatUsers(ctx context.Context, chatID uuid.UUID, requesterID uuid.UUID) ([]model.ChatUser, error) {
	if _, err := s.chatRepository.GetChat(ctx, chatID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, fmt.Errorf("%w: ID %v", errs.ErrChatNotFound, chatID)
		}
		return nil, fmt.Errorf("get chat %v: %w", chatID, err)
	}

	if _, err := s.chatUserRepository.GetChatUser(ctx, chatID, requesterID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Do not reveal whether the chat exists to a non-member.
			return nil, fmt.Errorf(
				"%w: user %v is not in chat %v",
				errs.ErrChatNotFound,
				requesterID,
				chatID,
			)
		}
		return nil, fmt.Errorf("get requester %v in chat %v: %w", requesterID, chatID, err)
	}

	users, err := s.chatUserRepository.GetChatUsers(ctx, chatID)
	if err != nil {
		return nil, fmt.Errorf("get chat %v users: %w", chatID, err)
	}
	slog.DebugContext(ctx, "chat_users_fetched", "chat_id", chatID, "count", len(users))

	return users, nil
}

func (s *Service) GetChatUserIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	userIDs, err := s.chatUserRepository.GetChatUserIDs(ctx, chatID)
	if err != nil {
		return nil, fmt.Errorf("get chat %v user ids: %w", chatID, err)
	}
	slog.DebugContext(ctx, "chat_user_ids_fetched", "chat_id", chatID, "count", len(userIDs))

	return userIDs, nil
}

func (s *Service) AddChatUsers(ctx context.Context, chatID uuid.UUID, userNames []string, requesterID uuid.UUID) error {
	chat, err := s.chatRepository.GetChat(ctx, chatID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: ID %v", errs.ErrChatNotFound, chatID)
		}
		return fmt.Errorf("get chat %v before adding users: %w", chatID, err)
	}

	requester, err := s.chatUserRepository.GetChatUser(ctx, chatID, requesterID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Do not reveal whether the chat exists to a non-member.
			return fmt.Errorf(
				"%w: user %v is not in chat %v",
				errs.ErrChatNotFound,
				requesterID,
				chatID,
			)
		}
		return fmt.Errorf("get requester %v before adding users: %w", requesterID, err)
	}

	if model.RolePriority[requester.Role] < model.RolePriority[model.Admin] {
		return fmt.Errorf(
			"%w: user %v has no permission to add users to chat %v",
			errs.ErrForbidden,
			requesterID,
			chatID,
		)
	}

	if !chat.IsGroup {
		return fmt.Errorf("%w: cannot add users to a personal chat", errs.ErrInvalidRequest)
	}

	names, err := normalizeUserNames(userNames)
	if err != nil {
		return err
	}

	userIDsMap, err := s.GetUserIDs(ctx, names)
	if err != nil {
		return fmt.Errorf("get user IDs before add to chat %v: %w", chatID, err)
	}

	missingNames := make([]string, 0)
	for _, name := range names {
		if _, ok := userIDsMap[name]; !ok {
			missingNames = append(missingNames, name)
		}
	}
	if len(missingNames) > 0 {
		return fmt.Errorf("%w: unknown user names: %s", errs.ErrUserNotFound, strings.Join(missingNames, ", "))
	}

	existingUsers, err := s.chatUserRepository.GetChatUsers(ctx, chatID)
	if err != nil {
		return fmt.Errorf("get chat %v users before add: %w", chatID, err)
	}

	existingIDs := make(map[uuid.UUID]struct{}, len(existingUsers))
	recipientIDs := make([]uuid.UUID, 0, len(existingUsers)+len(names))
	for _, user := range existingUsers {
		existingIDs[user.ID] = struct{}{}
		recipientIDs = append(recipientIDs, user.ID)
	}

	toAdd := make([]uuid.UUID, 0, len(names))
	seenIDs := make(map[uuid.UUID]struct{}, len(names))
	for _, name := range names {
		userID := userIDsMap[name]

		if userID == requesterID {
			continue
		}
		if _, ok := existingIDs[userID]; ok {
			continue
		}
		if _, ok := seenIDs[userID]; ok {
			continue
		}

		seenIDs[userID] = struct{}{}
		toAdd = append(toAdd, userID)
	}

	// Adding an existing participant or the requester is an idempotent no-op.
	if len(toAdd) == 0 {
		return nil
	}

	if len(toAdd) > maxUsersPerAdd {
		return fmt.Errorf(
			"%w: cannot add more than %d users at once",
			errs.ErrInvalidRequest,
			maxUsersPerAdd,
		)
	}

	if len(existingUsers)+len(toAdd) > maxChatUsers {
		return fmt.Errorf(
			"%w: chat %v cannot have more than %d users",
			errs.ErrChatUserLimit,
			chatID,
			maxChatUsers,
		)
	}

	requesterInfos, err := s.GetUserInfos(ctx, []uuid.UUID{requesterID})
	if err != nil {
		return fmt.Errorf("get requester %v info before adding users: %w", requesterID, err)
	}

	addedInfos, err := s.GetUserInfos(ctx, toAdd)
	if err != nil {
		return fmt.Errorf("get added users info before adding to chat %v: %w", chatID, err)
	}

	addedUserIDs, err := s.chatUserRepository.AddChatUsers(ctx, chatID, toAdd)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: ID %v", errs.ErrChatNotFound, chatID)
		}
		return fmt.Errorf("add chat %v users: %w", chatID, err)
	}
	slog.DebugContext(ctx, "chat_users_added", "chat_id", chatID, "user_ids", addedUserIDs)

	if len(addedUserIDs) > 0 {
		audit.Success(
			ctx,
			"chat.user.added",
			slog.Any("actor_id", requesterID),
			slog.Any("chat_id", chatID),
			slog.Any("target_ids", addedUserIDs),
		)
	}

	recipientIDs = append(recipientIDs, toAdd...)

	for _, addedUserID := range addedUserIDs {
		s.dispatcher.Publish(event.Event{
			Type:   event.CreateChatUser,
			ChatID: chatID,
			Payload: event.CreateChatUserEvent{
				UserID:      requesterID,
				UserName:    requesterInfos[requesterID].DisplayName(),
				NewUserID:   addedUserID,
				NewUserName: addedInfos[addedUserID].DisplayName(),
			},
		}, recipientIDs...)
	}

	return nil
}

func normalizeUserNames(userNames []string) ([]string, error) {
	if len(userNames) == 0 {
		return nil, fmt.Errorf("%w: user names are required", errs.ErrInvalidRequest)
	}

	names := make([]string, 0, len(userNames))
	seen := make(map[string]struct{}, len(userNames))
	for _, rawName := range userNames {
		name := strings.TrimSpace(rawName)
		if name == "" {
			return nil, fmt.Errorf("%w: empty user name", errs.ErrInvalidRequest)
		}
		if _, ok := seen[name]; ok {
			continue
		}

		seen[name] = struct{}{}
		names = append(names, name)
	}

	return names, nil
}

func (s *Service) DeleteChatUser(ctx context.Context, chatID uuid.UUID, userID uuid.UUID, requesterID uuid.UUID) error {
	chat, err := s.chatRepository.GetChat(ctx, chatID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: ID %v", errs.ErrChatNotFound, chatID)
		}
		return fmt.Errorf("get chat %v before deleting user: %w", chatID, err)
	}

	requester, err := s.chatUserRepository.GetChatUser(ctx, chatID, requesterID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Do not reveal whether the chat exists to a non-member.
			return fmt.Errorf(
				"%w: user %v is not in chat %v",
				errs.ErrChatNotFound,
				requesterID,
				chatID,
			)
		}
		return fmt.Errorf("get requester %v to perform delete: %w", requesterID, err)
	}

	if userID == requesterID {
		if !chat.IsGroup {
			// A personal chat cannot be left by one participant; use chat deletion.
			// This is a safe interim policy until the product decides whether
			// leaving should delete the personal chat for both participants.
			return fmt.Errorf(
				"%w: personal chat cannot be left; delete the chat instead",
				errs.ErrPersonalChatLeave,
			)
		}

		if requester.Role == model.Owner {
			owners, err := s.countChatOwners(ctx, chatID)
			if err != nil {
				return err
			}
			if owners <= 1 {
				return fmt.Errorf(
					"%w: chat %v must keep at least one owner",
					errs.ErrOwnerMustTransfer,
					chatID,
				)
			}
		}

		return s.deleteChatUserAndPublish(ctx, chatID, userID, requesterID)
	}

	user, err := s.chatUserRepository.GetChatUser(ctx, chatID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: user ID %v, chat ID %v", errs.ErrUserNotFound, userID, chatID)
		}
		return fmt.Errorf("get user %v to delete: %w", userID, err)
	}

	if model.RolePriority[requester.Role] <= model.RolePriority[user.Role] {
		return fmt.Errorf(
			"%w: user %v has no permission to delete user %v from chat %v",
			errs.ErrForbidden,
			requesterID,
			userID,
			chatID,
		)
	}

	return s.deleteChatUserAndPublish(ctx, chatID, userID, requesterID)
}

func (s *Service) countChatOwners(ctx context.Context, chatID uuid.UUID) (int, error) {
	users, err := s.chatUserRepository.GetChatUsers(ctx, chatID)
	if err != nil {
		return 0, fmt.Errorf("get chat %v users: %w", chatID, err)
	}

	owners := 0
	for _, user := range users {
		if user.Role == model.Owner {
			owners++
		}
	}

	return owners, nil
}

func (s *Service) deleteChatUserAndPublish(ctx context.Context, chatID, userID, requesterID uuid.UUID) error {
	userIDs, err := s.chatUserRepository.GetChatUserIDs(ctx, chatID)
	if err != nil {
		return fmt.Errorf("get chat %v user ids before delete: %w", chatID, err)
	}
	// The deleted user must receive the event too, so the recipient list is
	// captured before deletion and passed explicitly.
	userIDs = appendUniqueUserID(userIDs, userID)
	userIDs = appendUniqueUserID(userIDs, requesterID)

	infos, err := s.GetUserInfos(ctx, []uuid.UUID{requesterID, userID})
	if err != nil {
		return fmt.Errorf("get user infos before delete from chat %v: %w", chatID, err)
	}

	err = s.chatUserRepository.DeleteChatUser(ctx, chatID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrLastOwner) {
			return fmt.Errorf(
				"%w: chat %v must keep at least one owner",
				errs.ErrOwnerMustTransfer,
				chatID,
			)
		}
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: user ID %v, chat ID %v", errs.ErrUserNotFound, userID, chatID)
		}
		return fmt.Errorf("delete user %v from chat %v: %w", userID, chatID, err)
	}
	slog.DebugContext(ctx, "chat_user_removed", "chat_id", chatID, "user_id", userID)

	audit.Success(
		ctx,
		"chat.user.removed",
		slog.Any("actor_id", requesterID),
		slog.Any("chat_id", chatID),
		slog.Any("target_id", userID),
	)

	s.dispatcher.Publish(event.Event{
		Type:   event.DeleteChatUser,
		ChatID: chatID,
		Payload: event.DeleteChatUserEvent{
			UserID:          requesterID,
			UserName:        infos[requesterID].DisplayName(),
			DeletedUserID:   userID,
			DeletedUserName: infos[userID].DisplayName(),
		},
	}, userIDs...)

	return nil
}

func appendUniqueUserID(userIDs []uuid.UUID, userID uuid.UUID) []uuid.UUID {
	for _, id := range userIDs {
		if id == userID {
			return userIDs
		}
	}

	return append(userIDs, userID)
}

func (s *Service) UpdateChatUserRole(ctx context.Context, chatID, userID uuid.UUID, newRole model.Role, requesterID uuid.UUID) error {
	if _, ok := model.RolePriority[newRole]; !ok {
		return fmt.Errorf("%w: role name", errs.ErrInvalidRequest)
	}

	requester, err := s.chatUserRepository.GetChatUser(ctx, chatID, requesterID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Do not reveal whether the chat exists to a non-member.
			return fmt.Errorf(
				"%w: user %v is not in chat %v",
				errs.ErrChatNotFound,
				requesterID,
				chatID,
			)
		}
		return fmt.Errorf("get requester %v to perform role update: %w", requesterID, err)
	}

	if userID == requesterID {
		return fmt.Errorf("%w: cannot change own role", errs.ErrForbidden)
	}

	user, err := s.chatUserRepository.GetChatUser(ctx, chatID, userID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: user ID %v, chat ID %v", errs.ErrUserNotFound, userID, chatID)
		}
		return fmt.Errorf("get user %v to update: %w", userID, err)
	}

	if model.RolePriority[requester.Role] <= model.RolePriority[user.Role] {
		return fmt.Errorf(
			"%w: user %v has no permission to update user %v role",
			errs.ErrForbidden,
			requesterID,
			userID,
		)
	}

	if model.RolePriority[newRole] > model.RolePriority[requester.Role] {
		return fmt.Errorf(
			"%w: user %v cannot grant role %v",
			errs.ErrForbidden,
			requesterID,
			newRole,
		)
	}

	oldRole := user.Role
	err = s.chatUserRepository.UpdateChatUserRole(ctx, chatID, userID, newRole)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: user ID %v, chat ID %v", errs.ErrUserNotFound, userID, chatID)
		}
		return fmt.Errorf("update user %v role (to %v) in chat %v: %w", userID, newRole, chatID, err)
	}
	slog.DebugContext(ctx, "chat_user_role_updated", "chat_id", chatID, "user_id", userID, "role", newRole)

	audit.Success(
		ctx,
		"chat.user.role_changed",
		slog.Any("actor_id", requesterID),
		slog.Any("chat_id", chatID),
		slog.Any("target_id", userID),
		slog.Any("old_role", oldRole),
		slog.Any("new_role", newRole),
	)

	return nil
}

func (s *Service) HasPermission(ctx context.Context, chatID, requesterID uuid.UUID, role model.Role) bool {
	requester, err := s.GetChatUser(ctx, chatID, requesterID)
	if err != nil {
		return false
	}

	if model.RolePriority[requester.Role] < model.RolePriority[role] {
		return false
	}

	return true
}

func (s *Service) UserInChat(ctx context.Context, chatID, userID uuid.UUID) bool {
	result, err := s.chatUserRepository.UserInChat(ctx, chatID, userID)
	if err != nil {
		return false
	}

	return result
}

func (s *Service) GetPersonalChatsInterlocutors(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	chatsInterlocutors, err := s.chatUserRepository.GetPersonalChatsInterlocutors(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get personal chats interlocutors IDs of user %v: %w", userID, err)
	}

	return chatsInterlocutors, nil
}

func (s *Service) GetUserInfos(
	ctx context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]model.UserInfo, error) {
	userIDs = unique(userIDs)
	result := make(map[uuid.UUID]model.UserInfo, len(userIDs))

	if s.userInfoCache == nil {
		return s.fetchUserInfos(ctx, userIDs)
	}

	cachedInfos, err := s.userInfoCache.GetUserInfos(ctx, userIDs)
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

	fetched, err := s.fetchUserInfos(ctx, missingIDs)
	if err != nil {
		return nil, err
	}

	toCache := make(map[uuid.UUID]model.UserInfo, len(fetched))
	for id, info := range fetched {
		result[id] = info
		toCache[id] = info
	}

	if err := s.userInfoCache.UpsertUserInfos(ctx, toCache); err != nil {
		slog.WarnContext(ctx, "user_info_cache_set_failed", "error", err)
	}

	return result, nil
}

func (s *Service) fetchUserInfos(
	ctx context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]model.UserInfo, error) {
	result := make(map[uuid.UUID]model.UserInfo, len(userIDs))

	userInfos, err := s.profileClient.GetUsersByIDs(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: profile service (GetUsersByIDs): %w", errs.ErrExternalService, err)
	}

	for _, userInfo := range userInfos {
		result[userInfo.ID] = userInfo
	}

	return result, nil
}

func (s *Service) GetUserIDs(ctx context.Context, userLogins []string) (map[string]uuid.UUID, error) {
	userLogins = unique(userLogins)
	result := make(map[string]uuid.UUID, len(userLogins))

	userInfos, err := s.profileClient.GetUsersByLogins(ctx, userLogins)
	if err != nil {
		return nil, fmt.Errorf("%w: profile service (GetUsersByLogins): %w", errs.ErrExternalService, err)
	}

	for _, userInfo := range userInfos {
		result[userInfo.Login] = userInfo.ID
	}
	return result, nil
}

func unique[T comparable](values []T) []T {
	uniqueValues := make(map[T]struct{})
	for _, value := range values {
		uniqueValues[value] = struct{}{}
	}

	result := make([]T, 0, len(uniqueValues))
	for value := range uniqueValues {
		result = append(result, value)
	}

	return result
}
