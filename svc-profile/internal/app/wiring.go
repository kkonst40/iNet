package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/kkonst40/svc-profile/internal/adapter/sso"
	"github.com/kkonst40/svc-profile/internal/api"
	"github.com/kkonst40/svc-profile/internal/api/handler"
	profilehandler "github.com/kkonst40/svc-profile/internal/api/handler/profile"
	"github.com/kkonst40/svc-profile/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-profile/internal/api/middleware"
	"github.com/kkonst40/svc-profile/internal/config"
	profilepb "github.com/kkonst40/svc-profile/internal/gen/profile"
	pb "github.com/kkonst40/svc-profile/internal/gen/user"
	"github.com/kkonst40/svc-profile/internal/observability/metrics"
	"github.com/kkonst40/svc-profile/internal/repo"
	outboxrepo "github.com/kkonst40/svc-profile/internal/repo/outbox"
	"github.com/kkonst40/svc-profile/internal/service/auth"
	"github.com/kkonst40/svc-profile/internal/service/avatar"
	"github.com/kkonst40/svc-profile/internal/service/eventbus"
	outboxservice "github.com/kkonst40/svc-profile/internal/service/outbox"
	profileservice "github.com/kkonst40/svc-profile/internal/service/profile"
	"github.com/kkonst40/svc-profile/internal/service/storage"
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
		db.Close()
		return nil, err
	}
	slog.Info("redis_connected")

	photos, err := storage.NewS3(cfg)
	if err != nil {
		_ = redisClient.Close()
		db.Close()
		return nil, err
	}

	bucketCtx, bucketCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = photos.EnsureBucket(bucketCtx)
	bucketCancel()
	if err != nil {
		_ = redisClient.Close()
		db.Close()
		return nil, fmt.Errorf("ensure photo bucket: %w", err)
	}
	slog.Info("photo_storage_ready")

	conn, err := grpc.NewClient(
		cfg.SSOAddress,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(metrics.GRPCUnaryClientInterceptor("sso")),
	)
	if err != nil {
		_ = redisClient.Close()
		db.Close()
		return nil, fmt.Errorf("create SSO client: %w", err)
	}

	var (
		profileRepo     = repo.New(db, photos.PublicURL)
		ssoClient       = sso.NewClient(pb.NewUserServiceClient(conn))
		avatarGenerator = avatar.New(avatar.Config{
			Size:               cfg.Avatar.Size,
			JPEGQuality:        cfg.Avatar.JPEGQuality,
			MaxSourcePixels:    cfg.Avatar.MaxSourcePixels,
			MaxSourceDimension: cfg.Avatar.MaxSourceDimension,
		})
		profileService = profileservice.New(
			profileRepo,
			ssoClient,
			photos,
			avatarGenerator,
			cfg.Limits.NicknameMaxLength,
			cfg.Limits.BioMaxLength,
			cfg.Limits.PhotoMaxBytes,
		)
		tokenValidator = auth.NewTokenValidator(cfg)
		rateLimiter    = ratelimiter.NewRedis(redisClient, cfg.RateLimiter.RedisKeyPrefix)
		eventConsumer  = eventbus.NewConsumer(cfg, profileService)
		validator      = handler.NewValidatorWithMaxBodyBytes(cfg.MaxRequestBodyBytes)
		profileHandler = profilehandler.New(profileService, validator, cfg.Limits.PhotoMaxBytes)
		eventProducer  = eventbus.NewProducer(cfg)
		outboxRepo     = outboxrepo.New(db)
		outboxRelay    = outboxservice.New(
			outboxRepo,
			eventProducer,
			outboxservice.Config{},
		)
	)

	metrics.RegisterOutboxStats(outboxRepo.PendingStats)

	outboxCtx, outboxCancel := context.WithCancel(context.Background())

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(middleware.GRPCUnaryLogger()),
	)
	profilepb.RegisterProfileServiceServer(grpcServer, profilehandler.NewGRPC(profileService))

	router := api.NewRouter(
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
	slog.Info("grpc_server_initialized", "port", cfg.GRPCPort)

	return &App{
		server:           server,
		metricsServer:    metricsServer,
		grpcServer:       grpcServer,
		grpcPort:         cfg.GRPCPort,
		eventConsumer:    eventConsumer,
		consumerDone:     make(chan struct{}),
		eventProducer:    eventProducer,
		outboxDispatcher: outboxRelay,
		outboxCtx:        outboxCtx,
		outboxCancel:     outboxCancel,
		redisClient:      redisClient,
		grpcConn:         conn,
		db:               db,
	}, nil
}
