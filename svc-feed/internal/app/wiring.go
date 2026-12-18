package app

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/kkonst40/svc-feed/internal/adapter/media"
	"github.com/kkonst40/svc-feed/internal/adapter/profile"
	"github.com/kkonst40/svc-feed/internal/api"
	"github.com/kkonst40/svc-feed/internal/api/handler"
	commenthandler "github.com/kkonst40/svc-feed/internal/api/handler/comment"
	feedhandler "github.com/kkonst40/svc-feed/internal/api/handler/feed"
	likehandler "github.com/kkonst40/svc-feed/internal/api/handler/like"
	posthandler "github.com/kkonst40/svc-feed/internal/api/handler/post"
	profilehandler "github.com/kkonst40/svc-feed/internal/api/handler/profile"
	subscriptionhandler "github.com/kkonst40/svc-feed/internal/api/handler/subscription"
	"github.com/kkonst40/svc-feed/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-feed/internal/config"
	pb "github.com/kkonst40/svc-feed/internal/gen/profile"
	"github.com/kkonst40/svc-feed/internal/observability/metrics"
	commentrepo "github.com/kkonst40/svc-feed/internal/repository/comment"
	likerepo "github.com/kkonst40/svc-feed/internal/repository/like"
	postrepo "github.com/kkonst40/svc-feed/internal/repository/post"
	subscriptionrepo "github.com/kkonst40/svc-feed/internal/repository/subscription"
	"github.com/kkonst40/svc-feed/internal/service/auth"
	"github.com/kkonst40/svc-feed/internal/service/cache"
	commentservice "github.com/kkonst40/svc-feed/internal/service/comment"
	"github.com/kkonst40/svc-feed/internal/service/eventbus"
	likeservice "github.com/kkonst40/svc-feed/internal/service/like"
	"github.com/kkonst40/svc-feed/internal/service/login"
	postservice "github.com/kkonst40/svc-feed/internal/service/post"
	profileservice "github.com/kkonst40/svc-feed/internal/service/profile"
	subscriptionservice "github.com/kkonst40/svc-feed/internal/service/subscription"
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
		postRepository         = postrepo.New(db)
		likeRepository         = likerepo.New(db)
		commentRepository      = commentrepo.New(db)
		subscriptionRepository = subscriptionrepo.New(db)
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
		userInfoCache       = cache.NewRedisUserInfoCache(redisClient, time.Duration(cfg.UserInfoCacheTTLHours)*time.Hour)
		profileClient       = profile.NewClient(pb.NewProfileServiceClient(conn))
		loginResolver       = login.NewResolver(profileClient, userInfoCache)
		mediaClient         = media.NewClient(cfg.MediaURL, cfg.MediaInternalToken, time.Duration(cfg.MediaTimeoutSeconds)*time.Second)
		tokenValidator      = auth.NewTokenValidator(cfg)
		rateLimiter         = ratelimiter.NewRedis(redisClient, cfg.RateLimiter.RedisKeyPrefix)
		subscriptionService = subscriptionservice.New(subscriptionRepository, loginResolver)
		postService         = postservice.New(postRepository, loginResolver, mediaClient)
		likeService         = likeservice.New(likeRepository)
		commentService      = commentservice.New(commentRepository, postRepository, loginResolver)
		profileService      = profileservice.New(loginResolver, subscriptionRepository, postRepository)
	)

	eventConsumer := eventbus.NewConsumer(cfg, userInfoCache)

	slog.Info("services_initialized")

	var (
		validator           = handler.NewValidatorWithMaxBodyBytes(cfg.MaxRequestBodyBytes)
		feedHandler         = feedhandler.New(postService)
		postHandler         = posthandler.New(postService, validator)
		likeHandler         = likehandler.New(likeService)
		commentHandler      = commenthandler.New(commentService, validator)
		subscriptionHandler = subscriptionhandler.New(subscriptionService)
		profileHandler      = profilehandler.New(profileService)
	)
	slog.Info("handlers_initialized")

	router := api.NewRouter(
		feedHandler,
		postHandler,
		likeHandler,
		commentHandler,
		subscriptionHandler,
		profileHandler,
		tokenValidator,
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
		redisClient:   redisClient,
		grpcConn:      conn,
		db:            db,
	}, nil
}
