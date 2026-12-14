package dispatcher

import (
	"context"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/domain/event"
)

type Dispatcher struct {
	broadcaster  Broadcaster
	chatUserRepo ChatUserRepository
}

type Broadcaster interface {
	BroadcastToUsers(userIDs []uuid.UUID, e event.Event)
}

type ChatUserRepository interface {
	GetChatUserIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error)
}

func New(
	broadcaster Broadcaster,
	chatUserRepo ChatUserRepository,
) *Dispatcher {
	return &Dispatcher{
		broadcaster:  broadcaster,
		chatUserRepo: chatUserRepo,
	}
}

func (d *Dispatcher) Publish(e event.Event, userIDs ...uuid.UUID) {
	if len(userIDs) == 0 {
		userIDs, _ = d.chatUserRepo.GetChatUserIDs(context.TODO(), e.ChatID)
	}

	d.broadcaster.BroadcastToUsers(userIDs, e)
}
