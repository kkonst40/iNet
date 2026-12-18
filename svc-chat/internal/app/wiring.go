package app

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/kkonst40/svc-chat/internal/adapter/media"
	"github.com/kkonst40/svc-chat/internal/adapter/profile"
	"github.com/kkonst40/svc-chat/internal/api"
	"github.com/kkonst40/svc-chat/internal/api/handler"
	chathandler "github.com/kkonst40/svc-chat/internal/api/handler/chat"
	chatuserhandler "github.com/kkonst40/svc-chat/internal/api/handler/chatuser"
	mediahandler "github.com/kkonst40/svc-chat/internal/api/handler/media"
	messagehandler "github.com/kkonst40/svc-chat/internal/api/handler/message"
	wshandler "github.com/kkonst40/svc-chat/internal/api/handler/ws"
	wstickethandler "github.com/kkonst40/svc-chat/internal/api/handler/wsticket"
	"github.com/kkonst40/svc-chat/internal/api/limit/conntracker"
	"github.com/kkonst40/svc-chat/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-chat/internal/config"
	pb "github.com/kkonst40/svc-chat/internal/gen/profile"
	"github.com/kkonst40/svc-chat/internal/hub"
	"github.com/kkonst40/svc-chat/internal/observability/metrics"
	chatrepo "github.com/kkonst40/svc-chat/internal/repository/chat"
	chatuserrepo "github.com/kkonst40/svc-chat/internal/repository/chatuser"
	messagerepo "github.com/kkonst40/svc-chat/internal/repository/message"
	"github.com/kkonst40/svc-chat/internal/service/auth"
	"github.com/kkonst40/svc-chat/internal/service/cache"
	chatservice "github.com/kkonst40/svc-chat/internal/service/chat"
	chatmediaservice "github.com/kkonst40/svc-chat/internal/service/chatmedia"
	chatuserservice "github.com/kkonst40/svc-chat/internal/service/chatuser"
	"github.com/kkonst40/svc-chat/internal/service/dispatcher"
	"github.com/kkonst40/svc-chat/internal/service/eventbus"
	messageservice "github.com/kkonst40/svc-chat/internal/service/message"
	"github.com/kkonst40/svc-chat/internal/wsbus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func New(cfg *config.Config) (*App, error) {
	db, err := SetupDB(cfg.DB.User, cfg.DB.Password, cfg.DB.Host, cfg.DB.Port, cfg.DB.DBName)
	if err != nil {
		return nil, err
	}
	metrics.RegisterDBPool(db)
	slog.Info("database_connected")

	redisClient, err := SetupRedis(cfg.Redis.Host, cfg.Redis.Port, cfg.Redis.Password, cfg.Redis.DB)
	if err != nil {
		return nil, err
	}
	slog.Info("redis_connected")

	var (
		chatUserRepo = chatuserrepo.New(db)
		chatRepo     = chatrepo.New(db)
		messageRepo  = messagerepo.New(db)
	)

	slog.Info("repositories_initialized")

	conn, err := grpc.NewClient(
		cfg.ProfileAddress,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(metrics.GRPCUnaryClientInterceptor("profile")),
	)
	if err != nil {
		return nil, err
	}

	var (
		userInfoCache  = cache.NewRedisUserInfoCache(redisClient, time.Duration(cfg.UserInfoCacheTTLHours)*time.Hour)
		profileClient  = profile.NewClient(pb.NewProfileServiceClient(conn))
		mediaClient    = media.NewClient(cfg.MediaURL, cfg.MediaInternalToken, time.Duration(cfg.MediaTimeoutSeconds)*time.Second)
		wsHub          = hub.NewHub()
		wsBus          = wsbus.New(redisClient, cfg.WSEventChannel, wsHub)
		dispatcher     = dispatcher.New(wsBus, chatUserRepo)
		tokenValidator = auth.NewTokenValidator(cfg)
		ticketStore    = auth.NewTicketStore(redisClient, time.Duration(cfg.WSTicketTTLSeconds)*time.Second)
		rateLimiter    = ratelimiter.NewRedis(redisClient, cfg.RateLimiter.RedisKeyPrefix)
		connTracker    = conntracker.New(cfg.WSConnsPerUser)
	)

	eventConsumer := eventbus.NewConsumer(cfg, userInfoCache)

	var (
		chatUserService  = chatuserservice.New(chatUserRepo, chatRepo, dispatcher, profileClient, userInfoCache)
		chatService      = chatservice.New(chatRepo, chatUserService, dispatcher, mediaClient)
		messageService   = messageservice.New(messageRepo, chatService, chatUserService, dispatcher, 4096, mediaClient)
		chatMediaService = chatmediaservice.New(messageRepo, mediaClient)
	)
	slog.Info("services_initialized")

	var (
		validator        = handler.NewValidatorWithMaxBodyBytes(cfg.MaxRequestBodyBytes)
		chatUserHandler  = chatuserhandler.New(chatUserService, validator)
		chatHandler      = chathandler.New(chatService, validator)
		messageHandler   = messagehandler.New(messageService, validator)
		chatMediaHandler = mediahandler.New(chatMediaService)
		wsHandler        = wshandler.New(wsHub, connTracker)
		wsTicketHandler  = wstickethandler.New(ticketStore)
	)
	slog.Info("handlers_initialized")

	router := api.NewRouter(
		chatHandler,
		chatUserHandler,
		messageHandler,
		chatMediaHandler,
		wsHandler,
		wsTicketHandler,
		tokenValidator,
		ticketStore,
		rateLimiter,
		cfg,
	)

	server := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: router,
	}
	metricsServer := metrics.NewServer(":" + cfg.MetricsPort)

	slog.Info("http_server_initialized")

	return &App{
		server:        server,
		metricsServer: metricsServer,
		eventConsumer: eventConsumer,
		consumerDone:  make(chan struct{}),
		wsHub:         wsHub,
		wsBus:         wsBus,
		redisClient:   redisClient,
		grpcConn:      conn,
		db:            db,
	}, nil
}
