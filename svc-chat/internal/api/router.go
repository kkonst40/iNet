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
	rateLimiter ratelimiter.Limiter,
	cfg *config.Config,
) http.Handler {
	router := http.NewServeMux()

	readRule := ratelimiter.Rule{
		Class: "read",
		Rate:  float64(cfg.RateLimiter.Read.RPS),
		Burst: cfg.RateLimiter.Read.Burst,
	}
	writeRule := ratelimiter.Rule{
		Class: "write",
		Rate:  float64(cfg.RateLimiter.Write.RPS),
		Burst: cfg.RateLimiter.Write.Burst,
	}
	contentRule := ratelimiter.Rule{
		Class: "content",
		Rate:  float64(cfg.RateLimiter.Content.RPS),
		Burst: cfg.RateLimiter.Content.Burst,
	}
	heavyRule := ratelimiter.Rule{
		Class: "heavy",
		Rate:  float64(cfg.RateLimiter.Heavy.RPS),
		Burst: cfg.RateLimiter.Heavy.Burst,
	}

	handle := func(pattern string, rule ratelimiter.Rule, handler http.Handler) {
		router.Handle(pattern, middleware.LimitUser(rateLimiter, rule)(handler))
	}

	handle("GET /chats", readRule, http.HandlerFunc(chatHandler.GetChats))
	handle("POST /chats/personal", writeRule, http.HandlerFunc(chatHandler.CreatePersonalChat))
	handle("POST /chats/group", writeRule, http.HandlerFunc(chatHandler.CreateGroupChat))
	handle("GET /chats/{chatId}", readRule, http.HandlerFunc(chatHandler.GetChat))
	handle("PUT /chats/{chatId}", writeRule, http.HandlerFunc(chatHandler.UpdateChatName))
	handle("DELETE /chats/{chatId}", writeRule, http.HandlerFunc(chatHandler.DeleteChat))

	handle("GET /chatusers/{chatId}", readRule, http.HandlerFunc(chatUserHandler.GetChatUsers))
	handle("POST /chatusers/{chatId}", writeRule, http.HandlerFunc(chatUserHandler.AddChatUsers))
	handle("PUT /chatusers/{chatId}/{userId}", writeRule, http.HandlerFunc(chatUserHandler.UpdateChatUserRole))
	handle("DELETE /chatusers/{chatId}/{userId}", writeRule, http.HandlerFunc(chatUserHandler.DeleteChatUser))

	handle("GET /chats/{chatId}/messages", readRule, http.HandlerFunc(messageHandler.GetChatMessages))
	handle("POST /chats/{chatId}/messages", contentRule, http.HandlerFunc(messageHandler.CreateMessage))
	handle("POST /chats/{chatId}/messages/forward", contentRule, http.HandlerFunc(messageHandler.ForwardMessage))
	handle("PUT /messages/{msgId}", writeRule, http.HandlerFunc(messageHandler.UpdateMessage))
	handle("DELETE /messages/{msgId}", writeRule, http.HandlerFunc(messageHandler.DeleteMessage))
	handle("GET /media/{mediaId}", readRule, http.HandlerFunc(mediaHandler.Get))

	httpStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.Timeout(time.Duration(cfg.RequestTimeoutSeconds)*time.Second),
		middleware.Auth(tokenValidator),
	)

	wsStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.TicketAuth(ticketStore),
	)

	mainRouter := http.NewServeMux()
	mainRouter.Handle("/", httpStack(router))
	mainRouter.Handle(
		"POST /ws-ticket",
		httpStack(middleware.LimitUser(rateLimiter, heavyRule)(http.HandlerFunc(wsTicketHandler.Issue))),
	)
	mainRouter.Handle("GET /connect", wsStack(http.HandlerFunc(wsHandler.HandleConnection)))

	return mainRouter
}
