package api

import (
	"net/http"
	"time"

	chathandler "github.com/kkonst40/svc-chat/internal/api/handler/chat"
	chatuserhandler "github.com/kkonst40/svc-chat/internal/api/handler/chatuser"
	mediahandler "github.com/kkonst40/svc-chat/internal/api/handler/media"
	messagehandler "github.com/kkonst40/svc-chat/internal/api/handler/message"
	wshandler "github.com/kkonst40/svc-chat/internal/api/handler/ws"
	wstickethandler "github.com/kkonst40/svc-chat/internal/api/handler/wsticket"
	"github.com/kkonst40/svc-chat/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-chat/internal/api/middleware"
	"github.com/kkonst40/svc-chat/internal/config"
	"github.com/kkonst40/svc-chat/internal/service/auth"
)

func NewRouter(
	chatHandler *chathandler.Handler,
	chatUserHandler *chatuserhandler.Handler,
	messageHandler *messagehandler.Handler,
	mediaHandler *mediahandler.Handler,
	wsHandler *wshandler.Handler,
	wsTicketHandler *wstickethandler.Handler,
	tokenValidator *auth.TokenValidator,
	ticketStore *auth.TicketStore,
	rateLimiter *ratelimiter.IPRateLimiter,
	cfg *config.Config,
) http.Handler {
	router := http.NewServeMux()

	router.HandleFunc("GET /chats", chatHandler.GetChats)
	router.HandleFunc("POST /chats/personal", chatHandler.CreatePersonalChat)
	router.HandleFunc("POST /chats/group", chatHandler.CreateGroupChat)
	router.HandleFunc("GET /chats/{chatId}", chatHandler.GetChat)
	router.HandleFunc("PUT /chats/{chatId}", chatHandler.UpdateChatName)
	router.HandleFunc("DELETE /chats/{chatId}", chatHandler.DeleteChat)

	router.HandleFunc("GET /chatusers/{chatId}", chatUserHandler.GetChatUsers)
	router.HandleFunc("POST /chatusers/{chatId}", chatUserHandler.AddChatUsers)
	router.HandleFunc("PUT /chatusers/{chatId}/{userId}", chatUserHandler.UpdateChatUserRole)
	router.HandleFunc("DELETE /chatusers/{chatId}/{userId}", chatUserHandler.DeleteChatUser)

	router.HandleFunc("GET /chats/{chatId}/messages", messageHandler.GetChatMessages)
	router.HandleFunc("POST /chats/{chatId}/messages", messageHandler.CreateMessage)
	router.HandleFunc("POST /chats/{chatId}/messages/forward", messageHandler.ForwardMessage)
	router.HandleFunc("PUT /messages/{msgId}", messageHandler.UpdateMessage)
	router.HandleFunc("DELETE /messages/{msgId}", messageHandler.DeleteMessage)
	router.HandleFunc("GET /media/{mediaId}", mediaHandler.Get)

	httpStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.LimitRate(rateLimiter),
		middleware.Timeout(time.Duration(cfg.RequestTimeoutSeconds)*time.Second),
		middleware.Auth(tokenValidator),
	)

	wsStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.LimitRate(rateLimiter),
		middleware.TicketAuth(ticketStore),
	)

	mainRouter := http.NewServeMux()
	mainRouter.Handle("/", httpStack(router))
	mainRouter.Handle("POST /ws-ticket", httpStack(http.HandlerFunc(wsTicketHandler.Issue)))
	mainRouter.Handle("GET /connect", wsStack(http.HandlerFunc(wsHandler.HandleConnection)))

	return mainRouter
}
