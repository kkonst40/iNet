package message

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"uuid"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/observability/audit"
	"github.com/kkonst40/svc-chat/internal/observability/metrics"
	"github.com/kkonst40/svc-chat/internal/repository"
)

const maxMessageAttachments = 5

type Service struct {
	messageRepository MessageRepository
	chatService       ChatService
	chatUserService   ChatUserService
	dispatcher        Dispatcher
	media             MediaClient
	textMaxLength     int
}

type MessageRepository interface {
	GetMessage(ctx context.Context, msgID uuid.UUID) (model.Message, error)
	GetChatMessages(ctx context.Context, chatID uuid.UUID, from uuid.UUID, count int64) ([]model.Message, error)
	GetAttachments(ctx context.Context, messageIDs []uuid.UUID) (map[uuid.UUID][]model.Attachment, error)
	CreateMessage(ctx context.Context, msg *model.Message) error
	UpdateMessage(ctx context.Context, msg *model.Message) error
	DeleteMessage(ctx context.Context, msgID uuid.UUID) error
}

type MediaClient interface {
	Attach(
		ctx context.Context,
		mediaIDs []uuid.UUID,
		ownerID uuid.UUID,
		messageID uuid.UUID,
	) ([]model.MediaAsset, error)
	Link(ctx context.Context, mediaIDs []uuid.UUID, messageID uuid.UUID) ([]model.MediaAsset, error)
	Detach(ctx context.Context, messageID uuid.UUID) error
	GetMany(ctx context.Context, mediaIDs []uuid.UUID) ([]model.MediaAsset, error)
}

type Dispatcher interface {
	Publish(e event.Event, userIDs ...uuid.UUID)
}

type ChatService interface {
	ChatExists(ctx context.Context, chatID uuid.UUID) (bool, error)
}

type ChatUserService interface {
	GetChatUser(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) (model.ChatUser, error)
	GetUserInfos(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]model.UserInfo, error)
}

func New(
	messageRepository MessageRepository,
	chatService ChatService,
	chatUserService ChatUserService,
	dispatcher Dispatcher,
	textMaxLength int,
	media ...MediaClient,
) *Service {
	var mediaClient MediaClient
	if len(media) > 0 {
		mediaClient = media[0]
	}

	return &Service{
		messageRepository: messageRepository,
		chatService:       chatService,
		chatUserService:   chatUserService,
		dispatcher:        dispatcher,
		media:             mediaClient,
		textMaxLength:     textMaxLength,
	}
}

func (s *Service) GetChatMessages(ctx context.Context, chatID uuid.UUID, from uuid.UUID, count int64, requesterID uuid.UUID) ([]model.Message, error) {
	exists, err := s.chatService.ChatExists(ctx, chatID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf(
			"%w: chat %v",
			errs.ErrChatNotFound,
			chatID,
		)
	}
	if _, err := s.chatUserService.GetChatUser(ctx, chatID, requesterID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Do not reveal whether the chat exists to a non-member.
			return nil, fmt.Errorf("%w: chat %v", errs.ErrChatNotFound, chatID)
		}
		return nil, fmt.Errorf("get requester %v in chat %v: %w", requesterID, chatID, err)
	}

	messages, err := s.messageRepository.GetChatMessages(ctx, chatID, from, count)
	if err != nil {
		return nil, fmt.Errorf("get chat %v messages: %w", chatID, err)
	}
	slog.DebugContext(ctx, "messages_fetched", "chat_id", chatID, "count", len(messages))

	userIDs := make([]uuid.UUID, 0, len(messages)*2)
	for i := range messages {
		userIDs = append(userIDs, messages[i].UserID)
		if messages[i].ReplyTo != nil {
			userIDs = append(userIDs, messages[i].ReplyTo.UserID)
		}
		if messages[i].ForwardedFrom != nil {
			userIDs = append(userIDs, messages[i].ForwardedFrom.UserID)
		}
	}

	infos, err := s.chatUserService.GetUserInfos(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("get user infos: %w", err)
	}

	for i := range messages {
		messages[i].UserName = infos[messages[i].UserID].DisplayName()
		if messages[i].ReplyTo != nil {
			messages[i].ReplyTo.UserName = infos[messages[i].ReplyTo.UserID].DisplayName()
		}
		if messages[i].ForwardedFrom != nil {
			messages[i].ForwardedFrom.UserName = infos[messages[i].ForwardedFrom.UserID].DisplayName()
		}
	}

	if err := s.hydrateAttachments(ctx, messages); err != nil {
		return nil, err
	}

	return messages, nil
}

func (s *Service) CreateMessage(
	ctx context.Context,
	userID uuid.UUID,
	chatID uuid.UUID,
	text string,
	replyToMessageID *uuid.UUID,
	attachmentIDGroups ...[]uuid.UUID,
) (*model.Message, error) {
	if err := s.ensureChatMember(ctx, chatID, userID); err != nil {
		return nil, err
	}

	var attachmentIDs []uuid.UUID
	if len(attachmentIDGroups) > 0 {
		attachmentIDs = attachmentIDGroups[0]
	}
	attachmentIDs = uniqueIDs(attachmentIDs)
	if len(attachmentIDs) > maxMessageAttachments {
		return nil, fmt.Errorf(
			"%w: at most %d attachments are allowed",
			errs.ErrInvalidRequest,
			maxMessageAttachments,
		)
	}
	if strings.TrimSpace(text) == "" && len(attachmentIDs) == 0 {
		return nil, fmt.Errorf("%w: message must contain text or attachments", errs.ErrInvalidRequest)
	}
	if len([]rune(text)) > s.textMaxLength {
		return nil, fmt.Errorf("%w: message is too long", errs.ErrInvalidRequest)
	}

	var replyTo *model.MessagePreview
	if replyToMessageID != nil {
		repliedMsg, err := s.messageRepository.GetMessage(ctx, *replyToMessageID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return nil, fmt.Errorf("%w: ID %v", errs.ErrMsgNotFound, *replyToMessageID)
			}
			return nil, fmt.Errorf("get replied message %v: %w", *replyToMessageID, err)
		}

		if repliedMsg.ChatID != chatID {
			return nil, fmt.Errorf("%w: ID %v", errs.ErrMsgNotFound, *replyToMessageID)
		}

		replyTo = &model.MessagePreview{
			ID:     repliedMsg.ID,
			UserID: repliedMsg.UserID,
			Text:   repliedMsg.Text,
		}
	}

	newID := uuid.NewV7()
	msg := &model.Message{
		ID:               newID,
		UserID:           userID,
		ChatID:           chatID,
		Text:             limitText(text, s.textMaxLength),
		CreatedAt:        time.Now(),
		ReplyToMessageID: replyToMessageID,
		ReplyTo:          replyTo,
	}

	if len(attachmentIDs) > 0 {
		if s.media == nil {
			return nil, fmt.Errorf("%w: media client is not configured", errs.ErrExternalService)
		}

		assets, err := s.media.Attach(ctx, attachmentIDs, userID, newID)
		if err != nil {
			return nil, fmt.Errorf("attach message media: %w", err)
		}

		msg.Attachments, err = buildAttachments(attachmentIDs, assets)
		if err != nil {
			s.detachMessageMedia(ctx, newID)
			return nil, err
		}
	}

	if err := s.messageRepository.CreateMessage(ctx, msg); err != nil {
		if len(attachmentIDs) > 0 {
			s.detachMessageMedia(ctx, newID)
		}
		if errors.Is(err, repository.ErrNotFound) {
			return nil, fmt.Errorf("%w: ID %v", errs.ErrChatNotFound, chatID)
		}

		return nil, fmt.Errorf("create message: %w", err)
	}
	slog.DebugContext(ctx, "message_created", "message_id", msg.ID, "chat_id", chatID)

	messageKind := "text"
	if len(attachmentIDs) > 0 {
		messageKind = "media"
	}
	metrics.IncChatMessageCreated(messageKind)

	if err := s.publishCreateMessage(ctx, msg); err != nil {
		return nil, err
	}

	return msg, nil
}

func (s *Service) ForwardMessage(ctx context.Context, requesterID, targetChatID, sourceMessageID uuid.UUID) (*model.Message, error) {
	if err := s.ensureChatMember(ctx, targetChatID, requesterID); err != nil {
		return nil, err
	}

	source, err := s.messageRepository.GetMessage(ctx, sourceMessageID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return nil, fmt.Errorf("%w: ID %v", errs.ErrMsgNotFound, sourceMessageID)
		}
		return nil, fmt.Errorf("get source message %v: %w", sourceMessageID, err)
	}

	sourceAttachmentMap, err := s.messageRepository.GetAttachments(ctx, []uuid.UUID{source.ID})
	if err != nil {
		return nil, fmt.Errorf("get source message attachments: %w", err)
	}
	sourceAttachments := sourceAttachmentMap[source.ID]
	attachmentIDs := attachmentIDsOf(sourceAttachments)

	if _, err := s.chatUserService.GetChatUser(ctx, source.ChatID, requesterID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Do not reveal messages from chats the requester cannot access.
			return nil, fmt.Errorf("%w: ID %v", errs.ErrMsgNotFound, sourceMessageID)
		}
		return nil, fmt.Errorf("get requester %v in source chat %v: %w", requesterID, source.ChatID, err)
	}

	forwardedFromUserID := source.UserID
	if source.ForwardedFrom != nil {
		forwardedFromUserID = source.ForwardedFrom.UserID
	}

	infos, err := s.chatUserService.GetUserInfos(ctx, []uuid.UUID{forwardedFromUserID})
	if err != nil {
		return nil, fmt.Errorf("get forwarded author info: %w", err)
	}

	forwardedFrom := &model.ForwardedFrom{
		UserID:   forwardedFromUserID,
		UserName: infos[forwardedFromUserID].DisplayName(),
	}

	newID := uuid.NewV7()

	msg := &model.Message{
		ID:            newID,
		UserID:        requesterID,
		ChatID:        targetChatID,
		Text:          source.Text,
		CreatedAt:     time.Now(),
		ForwardedFrom: forwardedFrom,
	}

	if len(attachmentIDs) > 0 {
		if s.media == nil {
			return nil, fmt.Errorf("%w: media client is not configured", errs.ErrExternalService)
		}

		assets, attachErr := s.media.Link(ctx, attachmentIDs, newID)
		if attachErr != nil {
			return nil, fmt.Errorf("link forwarded message media: %w", attachErr)
		}

		msg.Attachments, err = buildAttachments(attachmentIDs, assets)
		if err != nil {
			s.detachMessageMedia(ctx, newID)
			return nil, err
		}
	}

	if err := s.messageRepository.CreateMessage(ctx, msg); err != nil {
		if len(attachmentIDs) > 0 {
			s.detachMessageMedia(ctx, newID)
		}
		if errors.Is(err, repository.ErrNotFound) {
			return nil, fmt.Errorf("%w: ID %v", errs.ErrChatNotFound, targetChatID)
		}

		return nil, fmt.Errorf("create forwarded message: %w", err)
	}
	slog.DebugContext(ctx, "message_forwarded", "message_id", msg.ID, "target_chat_id", targetChatID)
	metrics.IncChatMessageForwarded()

	if err := s.publishCreateMessage(ctx, msg); err != nil {
		return nil, err
	}

	return msg, nil
}

func (s *Service) ensureChatMember(ctx context.Context, chatID, userID uuid.UUID) error {
	exists, err := s.chatService.ChatExists(ctx, chatID)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%w: chat %v", errs.ErrChatNotFound, chatID)
	}

	if _, err := s.chatUserService.GetChatUser(ctx, chatID, userID); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			// Do not reveal whether the chat exists to a non-member.
			return fmt.Errorf("%w: chat %v", errs.ErrChatNotFound, chatID)
		}
		return fmt.Errorf("get user %v in chat %v: %w", userID, chatID, err)
	}

	return nil
}

func (s *Service) publishCreateMessage(ctx context.Context, msg *model.Message) error {
	userIDs := []uuid.UUID{msg.UserID}
	if msg.ReplyTo != nil {
		userIDs = append(userIDs, msg.ReplyTo.UserID)
	}

	infos, err := s.chatUserService.GetUserInfos(ctx, userIDs)
	if err != nil {
		return fmt.Errorf("get user infos: %w", err)
	}

	msg.UserName = infos[msg.UserID].DisplayName()
	if msg.ReplyTo != nil {
		msg.ReplyTo.UserName = infos[msg.ReplyTo.UserID].DisplayName()
	}

	eventPayload := event.CreateMsgEvent{
		MsgID:       msg.ID,
		UserID:      msg.UserID,
		UserName:    msg.UserName,
		Text:        msg.Text,
		Attachments: toEventAttachments(msg.Attachments),
	}
	if msg.ReplyTo != nil {
		eventPayload.ReplyTo = &event.ReplyToMsgEvent{
			MsgID:    msg.ReplyTo.ID,
			UserID:   msg.ReplyTo.UserID,
			UserName: msg.ReplyTo.UserName,
			Text:     msg.ReplyTo.Text,
		}
	}
	if msg.ForwardedFrom != nil {
		eventPayload.ForwardedFrom = &event.ForwardedFromMsgEvent{
			UserID:   msg.ForwardedFrom.UserID,
			UserName: msg.ForwardedFrom.UserName,
		}
	}

	s.dispatcher.Publish(event.Event{
		Type:    event.CreateMsg,
		ChatID:  msg.ChatID,
		Payload: eventPayload,
	})

	return nil
}

func (s *Service) UpdateMessage(ctx context.Context, msgID uuid.UUID, text string, requesterID uuid.UUID) error {
	msg, err := s.messageRepository.GetMessage(ctx, msgID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: ID %v", errs.ErrMsgNotFound, msgID)
		}
		return fmt.Errorf("get message %v to update: %w", msgID, err)
	}

	if msg.UserID != requesterID {
		return fmt.Errorf(
			"%w: user %v has no permission to update message %v",
			errs.ErrForbidden,
			requesterID,
			msgID,
		)
	}

	if msg.ForwardedFrom != nil {
		return fmt.Errorf("%w: forwarded message %v cannot be edited", errs.ErrForbidden, msgID)
	}

	attachmentMap, err := s.messageRepository.GetAttachments(ctx, []uuid.UUID{msgID})
	if err != nil {
		return fmt.Errorf("get message %v attachments: %w", msgID, err)
	}
	msg.Attachments = attachmentMap[msgID]

	if strings.TrimSpace(text) == "" && len(msg.Attachments) == 0 {
		return fmt.Errorf("%w: message must contain text or attachments", errs.ErrInvalidRequest)
	}
	if len([]rune(text)) > s.textMaxLength {
		return fmt.Errorf("%w: message is too long", errs.ErrInvalidRequest)
	}

	newMsg := &model.Message{
		ID:               msgID,
		UserID:           msg.UserID,
		ChatID:           msg.ChatID,
		Text:             limitText(text, s.textMaxLength),
		CreatedAt:        msg.CreatedAt,
		ReplyToMessageID: msg.ReplyToMessageID,
		ReplyTo:          msg.ReplyTo,
		ForwardedFrom:    msg.ForwardedFrom,
		Attachments:      msg.Attachments,
	}

	err = s.messageRepository.UpdateMessage(ctx, newMsg)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: ID %v", errs.ErrMsgNotFound, msgID)
		}
		return fmt.Errorf("update message %v: %w", msgID, err)
	}
	slog.DebugContext(ctx, "message_updated", "message_id", msgID)

	s.dispatcher.Publish(event.Event{
		Type:   event.UpdateMsg,
		ChatID: msg.ChatID,
		Payload: event.UpdateMsgEvent{
			MsgID: msgID,
			Text:  newMsg.Text,
		},
	})

	return nil
}

func (s *Service) DeleteMessage(ctx context.Context, msgID uuid.UUID, requesterID uuid.UUID) error {
	msg, err := s.messageRepository.GetMessage(ctx, msgID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: ID %v", errs.ErrMsgNotFound, msgID)
		}
		return fmt.Errorf("get message %v to delete: %w", msgID, err)
	}

	isOwnMessage := msg.UserID == requesterID
	if !isOwnMessage {
		requester, err := s.chatUserService.GetChatUser(ctx, msg.ChatID, requesterID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				// Do not reveal whether the chat exists to a non-member.
				return fmt.Errorf("%w: chat %v", errs.ErrChatNotFound, msg.ChatID)
			}
			return fmt.Errorf("get requester %v to delete message: %w", requesterID, err)
		}

		sender, err := s.chatUserService.GetChatUser(ctx, msg.ChatID, msg.UserID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return fmt.Errorf("%w: user ID %v", errs.ErrUserNotFound, msg.UserID)
			}
			return fmt.Errorf("get user %v to delete his message: %w", msg.UserID, err)
		}

		if model.RolePriority[requester.Role] <= model.RolePriority[sender.Role] {
			return fmt.Errorf(
				"%w: user %v has no permission to delete message %v",
				errs.ErrForbidden,
				requesterID,
				msgID,
			)
		}
	}

	attachmentMap, err := s.messageRepository.GetAttachments(ctx, []uuid.UUID{msgID})
	if err != nil {
		return fmt.Errorf("get message %v attachments: %w", msgID, err)
	}

	err = s.messageRepository.DeleteMessage(ctx, msgID)
	if err != nil {
		return fmt.Errorf("delete message %v: %w", msgID, err)
	}
	slog.DebugContext(ctx, "message_deleted", "message_id", msgID)

	if len(attachmentMap[msgID]) > 0 {
		s.detachMessageMedia(ctx, msgID)
	}

	if !isOwnMessage {
		audit.Success(
			ctx,
			"chat.message.deleted",
			slog.Any("actor_id", requesterID),
			slog.Any("chat_id", msg.ChatID),
			slog.Any("target_id", msgID),
			slog.Any("message_id", msgID),
		)
	}

	s.dispatcher.Publish(event.Event{
		Type:   event.DeleteMsg,
		ChatID: msg.ChatID,
		Payload: event.DeleteMsgEvent{
			MsgID: msgID,
		},
	})

	return nil
}

func (s *Service) hydrateAttachments(ctx context.Context, messages []model.Message) error {
	if len(messages) == 0 {
		return nil
	}

	messageIDs := make([]uuid.UUID, 0, len(messages))
	for _, message := range messages {
		messageIDs = append(messageIDs, message.ID)
	}

	attachmentMap, err := s.messageRepository.GetAttachments(ctx, messageIDs)
	if err != nil {
		return fmt.Errorf("get message attachments: %w", err)
	}

	mediaIDSet := make(map[uuid.UUID]struct{})
	mediaIDs := make([]uuid.UUID, 0)
	for _, attachments := range attachmentMap {
		for _, attachment := range attachments {
			if _, ok := mediaIDSet[attachment.ID]; ok {
				continue
			}
			mediaIDSet[attachment.ID] = struct{}{}
			mediaIDs = append(mediaIDs, attachment.ID)
		}
	}

	assetsByID := make(map[uuid.UUID]model.MediaAsset, len(mediaIDs))
	if len(mediaIDs) > 0 && s.media != nil {
		assets, mediaErr := s.media.GetMany(ctx, mediaIDs)
		if mediaErr != nil {
			slog.WarnContext(ctx, "message_attachments_unavailable", "error", mediaErr)
		} else {
			for _, asset := range assets {
				assetsByID[asset.ID] = asset
			}
		}
	}

	for i := range messages {
		attachments := attachmentMap[messages[i].ID]
		result := make([]model.Attachment, 0, len(attachments))
		for _, attachment := range attachments {
			asset, ok := assetsByID[attachment.ID]
			if !ok {
				continue
			}

			attachment.Kind = asset.Kind
			attachment.FileName = asset.FileName
			attachment.Width = asset.Width
			attachment.Height = asset.Height
			attachment.ContentType = asset.ContentType
			attachment.SizeBytes = asset.Size
			result = append(result, attachment)
		}
		messages[i].Attachments = result
	}

	return nil
}

func (s *Service) detachMessageMedia(ctx context.Context, messageID uuid.UUID) {
	if s.media == nil {
		return
	}

	if err := s.media.Detach(ctx, messageID); err != nil {
		slog.WarnContext(ctx, "message_media_detach_failed", "message_id", messageID, "error", err)
	}
}

func buildAttachments(
	mediaIDs []uuid.UUID,
	assets []model.MediaAsset,
) ([]model.Attachment, error) {
	byID := make(map[uuid.UUID]model.MediaAsset, len(assets))
	for _, asset := range assets {
		byID[asset.ID] = asset
	}

	result := make([]model.Attachment, 0, len(mediaIDs))
	for _, mediaID := range mediaIDs {
		asset, ok := byID[mediaID]
		if !ok {
			return nil, fmt.Errorf("%w: media %v is unavailable", errs.ErrExternalService, mediaID)
		}

		result = append(result, model.Attachment{
			ID:          asset.ID,
			Kind:        asset.Kind,
			FileName:    asset.FileName,
			Width:       asset.Width,
			Height:      asset.Height,
			ContentType: asset.ContentType,
			SizeBytes:   asset.Size,
		})
	}

	return result, nil
}

func attachmentIDsOf(attachments []model.Attachment) []uuid.UUID {
	result := make([]uuid.UUID, 0, len(attachments))
	for _, attachment := range attachments {
		result = append(result, attachment.ID)
	}

	return result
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

func toEventAttachments(attachments []model.Attachment) []event.AttachmentMsgEvent {
	result := make([]event.AttachmentMsgEvent, 0, len(attachments))
	for _, attachment := range attachments {
		thumbURL := ""
		if attachment.IsImage() {
			thumbURL = "/api/chat/media/" + attachment.ID.String() + "?variant=thumb"
		}

		result = append(result, event.AttachmentMsgEvent{
			ID:          attachment.ID,
			Kind:        attachment.Kind,
			FileName:    attachment.FileName,
			Width:       attachment.Width,
			Height:      attachment.Height,
			ContentType: attachment.ContentType,
			Size:        attachment.SizeBytes,
			URL:         "/api/chat/media/" + attachment.ID.String(),
			ThumbURL:    thumbURL,
		})
	}

	return result
}

func limitText(s string, maxChars int) string {
	if len(s) <= maxChars {
		return s
	}

	count := 0
	for byteIndex := range s {
		if count == maxChars {
			return s[:byteIndex]
		}
		count++
	}
	return s
}
