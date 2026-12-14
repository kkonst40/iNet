package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/observability/audit"
	"github.com/kkonst40/svc-chat/internal/repository"
)

type Service struct {
	chatRepository  ChatRepository
	chatUserService ChatUserService
	dispatcher      Dispatcher
	media           MediaClient
}

type MediaClient interface {
	Detach(ctx context.Context, messageID uuid.UUID) error
}

type ChatRepository interface {
	GetChat(ctx context.Context, chatID uuid.UUID) (model.Chat, error)
	GetUserChats(ctx context.Context, userID uuid.UUID, filter model.ChatFilter) ([]model.Chat, error)
	CreateGroupChat(ctx context.Context, chat *model.Chat, creatorID uuid.UUID, userIDs []uuid.UUID) error
	CreatePersonalChat(ctx context.Context, chat *model.Chat, userID1, userID2 uuid.UUID) error
	UpdateChatName(ctx context.Context, chatID uuid.UUID, name string) error
	DeleteChat(ctx context.Context, chatID uuid.UUID) error
	DeletePersonalChat(ctx context.Context, userID1, userID2 uuid.UUID) error
	GetChatMediaLinks(ctx context.Context, chatID uuid.UUID) ([]model.ChatMediaLink, error)
	ChatExists(ctx context.Context, chatID uuid.UUID) (bool, error)
}

type ChatUserService interface {
	GetChatUser(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (model.ChatUser, error)
	GetChatUserIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error)
	GetUserIDs(ctx context.Context, userLogins []string) (map[string]uuid.UUID, error)
	GetUserInfos(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]model.UserInfo, error)
	GetPersonalChatsInterlocutors(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
	AddChatUsers(ctx context.Context, chatID uuid.UUID, userNames []string, requesterID uuid.UUID) error
}

type Dispatcher interface {
	Publish(e event.Event, userIDs ...uuid.UUID)
}

func New(
	chatRepository ChatRepository,
	chatUserService ChatUserService,
	dispatcher Dispatcher,
	media ...MediaClient,
) *Service {
	var mediaClient MediaClient
	if len(media) > 0 {
		mediaClient = media[0]
	}

	return &Service{
		chatRepository:  chatRepository,
		chatUserService: chatUserService,
		dispatcher:      dispatcher,
		media:           mediaClient,
	}
}

func (s *Service) GetChat(ctx context.Context, chatID uuid.UUID) (model.Chat, error) {
	chat, err := s.chatRepository.GetChat(ctx, chatID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return model.Chat{}, fmt.Errorf("%w: id %v", errs.ErrChatNotFound, chatID)
		}
		return model.Chat{}, fmt.Errorf("get chat %v: %w", chatID, err)
	}
	slog.DebugContext(ctx, "chat_fetched", "chat_id", chatID)

	return chat, nil
}

func (s *Service) GetUserChats(ctx context.Context, userID uuid.UUID, filter model.ChatFilter) ([]model.Chat, error) {
	chats, err := s.chatRepository.GetUserChats(ctx, userID, filter)
	if err != nil {
		return nil, fmt.Errorf("get user %v chats: %w", userID, err)
	}
	slog.DebugContext(ctx, "chats_fetched", "user_id", userID, "count", len(chats))

	if filter == model.GroupChats {
		return chats, nil
	}

	chatsInterlocutors, err := s.chatUserService.GetPersonalChatsInterlocutors(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get user %v chats: %w", userID, err)
	}

	userIDs := make([]uuid.UUID, 0, len(chatsInterlocutors))
	for _, interlocutorID := range chatsInterlocutors {
		userIDs = append(userIDs, interlocutorID)
	}

	infos, err := s.chatUserService.GetUserInfos(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("get user %v chats: %w", userID, err)
	}

	for i := range chats {
		if chats[i].IsGroup {
			continue
		}

		interlocutorID, ok := chatsInterlocutors[chats[i].ID]
		if !ok {
			continue
		}

		chats[i].InterlocutorID = &interlocutorID
		chats[i].Name = infos[interlocutorID].DisplayName()
	}

	return chats, nil
}

func (s *Service) CreateGroupChat(ctx context.Context, name string, userNames []string, requesterID uuid.UUID) (model.Chat, error) {
	newID := uuid.NewV7()

	chat := model.Chat{
		ID:            newID,
		Name:          name,
		IsGroup:       true,
		LastMessageAt: time.Now(),
	}

	userIDsMap, err := s.chatUserService.GetUserIDs(ctx, userNames)
	if err != nil {
		return model.Chat{}, fmt.Errorf("get user IDs before create chat: %w", err)
	}

	userIDs := make([]uuid.UUID, 0, len(userIDsMap))
	for _, userName := range userNames {
		userID, ok := userIDsMap[userName]
		if ok {
			userIDs = append(userIDs, userID)
		}
	}

	err = s.chatRepository.CreateGroupChat(ctx, &chat, requesterID, userIDs)
	if err != nil {
		return model.Chat{}, fmt.Errorf("create chat: %w", err)
	}
	slog.DebugContext(ctx, "chat_created", "chat_id", chat.ID)

	audit.Success(
		ctx,
		"chat.created",
		slog.Any("actor_id", requesterID),
		slog.Any("chat_id", chat.ID),
		slog.Any("target_ids", userIDs),
	)

	// The repository already inserted the creator and all initial participants.
	// Calling AddChatUsers here would re-run its authorization/limit checks after
	// the chat was committed and could turn a successful creation into an error.
	s.dispatcher.Publish(event.Event{
		Type:   event.CreateChat,
		ChatID: newID,
		Payload: event.CreateChatEvent{
			Name: name,
		},
	})

	return chat, nil
}

func (s *Service) CreatePersonalChat(ctx context.Context, userID1 uuid.UUID, userName2 string) (model.Chat, error) {
	newID := uuid.NewV7()

	chat := model.Chat{
		ID:            newID,
		Name:          "",
		IsGroup:       false,
		LastMessageAt: time.Now(),
	}

	idMap, err := s.chatUserService.GetUserIDs(ctx, []string{userName2})
	if err != nil {
		return model.Chat{}, fmt.Errorf("create personal chat: %w", err)
	}

	userID2, ok := idMap[userName2]
	if !ok {
		return model.Chat{}, fmt.Errorf("%w: name", errs.ErrUserNotFound)
	}

	err = s.chatRepository.CreatePersonalChat(ctx, &chat, userID1, userID2)
	if err != nil {
		return model.Chat{}, fmt.Errorf("create personal chat: %w", err)
	}
	slog.DebugContext(ctx, "personal_chat_created", "chat_id", chat.ID)

	audit.Success(
		ctx,
		"chat.created",
		slog.Any("actor_id", userID1),
		slog.Any("chat_id", chat.ID),
		slog.Any("target_id", userID2),
	)

	s.dispatcher.Publish(event.Event{
		Type:   event.CreateChat,
		ChatID: newID,
		Payload: event.CreateChatEvent{
			Name: "",
		},
	})

	return chat, nil
}

func (s *Service) UpdateChatName(ctx context.Context, chatID uuid.UUID, name string, requesterID uuid.UUID) error {
	if err := s.authorizeChat(ctx, chatID, requesterID, model.Admin); err != nil {
		return err
	}

	err := s.chatRepository.UpdateChatName(ctx, chatID, name)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: ID %v", errs.ErrChatNotFound, chatID)
		}
		return fmt.Errorf("update chat %v name: %w", chatID, err)
	}
	slog.DebugContext(ctx, "chat_renamed", "chat_id", chatID)

	audit.Success(
		ctx,
		"chat.renamed",
		slog.Any("actor_id", requesterID),
		slog.Any("chat_id", chatID),
		slog.Any("target_id", chatID),
	)

	s.dispatcher.Publish(event.Event{
		Type:   event.UpdateChat,
		ChatID: chatID,
		Payload: event.UpdateChatEvent{
			Name: name,
		},
	})

	return nil
}

func (s *Service) DeleteChat(ctx context.Context, chatID uuid.UUID, requesterID uuid.UUID) error {
	if err := s.authorizeChat(ctx, chatID, requesterID, model.Owner); err != nil {
		return err
	}

	userIDs, err := s.chatUserService.GetChatUserIDs(ctx, chatID)
	if err != nil {
		return fmt.Errorf("get chat %v user ids: %w", chatID, err)
	}

	mediaLinks, err := s.chatRepository.GetChatMediaLinks(ctx, chatID)
	if err != nil {
		return fmt.Errorf("get chat %v media links: %w", chatID, err)
	}

	err = s.chatRepository.DeleteChat(ctx, chatID)
	if err != nil {
		return fmt.Errorf("delete chat %v: %w", chatID, err)
	}
	slog.DebugContext(ctx, "chat_deleted", "chat_id", chatID)

	if s.media != nil {
		detached := make(map[uuid.UUID]struct{})
		for _, link := range mediaLinks {
			if _, ok := detached[link.MessageID]; ok {
				continue
			}
			detached[link.MessageID] = struct{}{}

			if err := s.media.Detach(ctx, link.MessageID); err != nil {
				slog.WarnContext(ctx, "chat_media_detach_failed",
					"chat_id", chatID,
					"message_id", link.MessageID,
					"error", err,
				)
			}
		}
	}

	audit.Success(
		ctx,
		"chat.deleted",
		slog.Any("actor_id", requesterID),
		slog.Any("chat_id", chatID),
		slog.Any("target_ids", userIDs),
	)

	s.dispatcher.Publish(event.Event{
		Type:    event.DeleteChat,
		ChatID:  chatID,
		Payload: event.DeleteChatEvent{},
	}, userIDs...)

	return nil
}

func (s *Service) authorizeChat(ctx context.Context, chatID, requesterID uuid.UUID, minRole model.Role) error {
	if _, err := s.chatRepository.GetChat(ctx, chatID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: ID %v", errs.ErrChatNotFound, chatID)
		}
		return fmt.Errorf("get chat %v: %w", chatID, err)
	}

	requester, err := s.chatUserService.GetChatUser(ctx, chatID, requesterID)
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
		return fmt.Errorf("get chat %v user %v: %w", chatID, requesterID, err)
	}

	if model.RolePriority[requester.Role] < model.RolePriority[minRole] {
		return fmt.Errorf(
			"%w: user %v has no permission in chat %v",
			errs.ErrForbidden,
			requesterID,
			chatID,
		)
	}

	return nil
}

func (s *Service) ChatExists(ctx context.Context, chatID uuid.UUID) (bool, error) {
	exists, err := s.chatRepository.ChatExists(ctx, chatID)
	if err != nil {
		return false, fmt.Errorf("check chat %v existence: %w", chatID, err)
	}

	return exists, nil
}
