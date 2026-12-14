package chatmedia

import (
	"context"
	"fmt"
	"uuid"

	errs "github.com/kkonst40/svc-chat/internal/domain/errors"
	"github.com/kkonst40/svc-chat/internal/domain/model"
)

type MessageRepository interface {
	UserHasMediaAccess(ctx context.Context, mediaID uuid.UUID, userID uuid.UUID) (bool, error)
}

type MediaClient interface {
	Open(ctx context.Context, mediaID uuid.UUID, variant string) (model.MediaContent, error)
}

type Service struct {
	messages MessageRepository
	media    MediaClient
}

func New(messages MessageRepository, media MediaClient) *Service {
	return &Service{messages: messages, media: media}
}

func (s *Service) GetContent(
	ctx context.Context,
	mediaID uuid.UUID,
	userID uuid.UUID,
	variant string,
) (model.MediaContent, error) {
	if variant != "" && variant != "full" && variant != "thumb" {
		return model.MediaContent{}, fmt.Errorf("%w: unknown media variant", errs.ErrInvalidRequest)
	}

	allowed, err := s.messages.UserHasMediaAccess(ctx, mediaID, userID)
	if err != nil {
		return model.MediaContent{}, fmt.Errorf("check media access: %w", err)
	}
	if !allowed {
		// Do not reveal whether the media or chat exists to a non-member.
		return model.MediaContent{}, fmt.Errorf("%w: media %v", errs.ErrMsgNotFound, mediaID)
	}

	content, err := s.media.Open(ctx, mediaID, variant)
	if err != nil {
		return model.MediaContent{}, err
	}

	return content, nil
}
