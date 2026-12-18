package app

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/kkonst40/svc-media/internal/api"
	"github.com/kkonst40/svc-media/internal/api/handler/internalmedia"
	mediahandler "github.com/kkonst40/svc-media/internal/api/handler/media"
	"github.com/kkonst40/svc-media/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-media/internal/config"
	"github.com/kkonst40/svc-media/internal/observability/metrics"
	mediarepo "github.com/kkonst40/svc-media/internal/repository/media"
	"github.com/kkonst40/svc-media/internal/service/auth"
	"github.com/kkonst40/svc-media/internal/service/imaging"
	mediaservice "github.com/kkonst40/svc-media/internal/service/media"
	"github.com/kkonst40/svc-media/internal/service/storage"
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

	store, err := storage.NewS3(cfg)
	if err != nil {
		_ = redisClient.Close()
		db.Close()
		return nil, err
	}

	bucketCtx, bucketCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = store.EnsureBuckets(bucketCtx)
	bucketCancel()
	if err != nil {
		_ = redisClient.Close()
		db.Close()
		return nil, err
	}
	slog.Info("media_storage_ready")

	processor := imaging.New(imaging.Config{
		MaxSourcePixels:    cfg.Limits.MaxSourcePixels,
		MaxSourceDimension: cfg.Limits.MaxSourceDimension,
		PostFullDimension:  cfg.Limits.PostFullDimension,
		PostThumbDimension: cfg.Limits.PostThumbDimension,
		ChatFullDimension:  cfg.Limits.ChatFullDimension,
		ChatThumbDimension: cfg.Limits.ChatThumbDimension,
		JPEGQuality:        cfg.Limits.JPEGQuality,
	})

	mediaService := mediaservice.New(
		mediarepo.New(db),
		store,
		processor,
		mediaservice.Config{
			MaxUploadBytes:    cfg.Limits.MaxUploadBytes,
			PendingTTL:        cfg.Limits.PendingTTL,
			MaxConcurrentJobs: cfg.Limits.MaxConcurrentJobs,
		},
	)

	tokenValidator := auth.NewTokenValidator(cfg)
	rateLimiter := ratelimiter.NewRedis(redisClient, cfg.RateLimiter.RedisKeyPrefix)
	publicHandler := mediahandler.New(mediaService, cfg.Limits.MaxUploadBytes)
	internalHandler := internalmedia.New(mediaService)

	router := api.NewRouter(
		publicHandler,
		internalHandler,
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
		server:          server,
		metricsServer:   metricsServer,
		redisClient:     redisClient,
		mediaService:    mediaService,
		cleanupInterval: cfg.Limits.CleanupInterval,
		db:              db,
	}, nil
}
