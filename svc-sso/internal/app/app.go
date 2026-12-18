package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kkonst40/svc-sso/internal/api/handler"
	"github.com/kkonst40/svc-sso/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-sso/internal/api/middleware"
	"github.com/kkonst40/svc-sso/internal/config"
	pb "github.com/kkonst40/svc-sso/internal/gen/user"
	"github.com/kkonst40/svc-sso/internal/observability/metrics"
	outboxrepo "github.com/kkonst40/svc-sso/internal/repo/outbox"
	sessionrepo "github.com/kkonst40/svc-sso/internal/repo/session"
	userrepo "github.com/kkonst40/svc-sso/internal/repo/user"
	"github.com/kkonst40/svc-sso/internal/service/auth"
	"github.com/kkonst40/svc-sso/internal/service/credvalidator"
	"github.com/kkonst40/svc-sso/internal/service/eventbus"
	outboxservice "github.com/kkonst40/svc-sso/internal/service/outbox"
	"github.com/kkonst40/svc-sso/internal/service/pwdhasher"
	userservice "github.com/kkonst40/svc-sso/internal/service/user"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
)

type App struct {
	httpServer       *http.Server
	metricsServer    *http.Server
	grpcServer       *grpc.Server
	grpcPort         string
	db               *pgxpool.Pool
	redis            *redis.Client
	eventProducer    *eventbus.Producer
	outboxDispatcher *outboxservice.Dispatcher
	outboxCtx        context.Context
	outboxCancel     context.CancelFunc
	outboxDone       chan struct{}
}

func New(cfg *config.Config) (*App, error) {
	db, err := SetupDB(cfg.DB.User, cfg.DB.Password, cfg.DB.Host, cfg.DB.Port, cfg.DB.DBName)
	if err != nil {
		return nil, err
	}
	metrics.RegisterDBPool(db)

	redisClient, err := SetupRedis(cfg.Redis.Host, cfg.Redis.Port, cfg.Redis.Password, cfg.Redis.DB)
	if err != nil {
		db.Close()
		return nil, err
	}

	eventProducer := eventbus.NewProducer(cfg)

	var (
		jwtProvider   = auth.NewJWTProvider(cfg)
		pwdHasher     = pwdhasher.New()
		credValidator = credvalidator.New(cfg)
	)

	var (
		userRepo    = userrepo.New(db)
		sessionRepo = sessionrepo.New(redisClient, cfg.Refresh.TTL(), cfg.Refresh.GraceTTL())
		outboxRepo  = outboxrepo.New(db)
		userService = userservice.New(
			jwtProvider,
			pwdHasher,
			credValidator,
			userRepo,
			sessionRepo,
		)
		userHandler = handler.New(userService, cfg)
	)

	metrics.RegisterOutboxStats(outboxRepo.PendingStats)

	outboxDispatcher := outboxservice.New(
		outboxRepo,
		eventProducer,
		outboxservice.Config{
			PollInterval: time.Duration(cfg.Outbox.PollIntervalMillis) * time.Millisecond,
			BatchSize:    cfg.Outbox.BatchSize,
		},
	)

	outboxCtx, outboxCancel := context.WithCancel(context.Background())

	router := http.NewServeMux()

	rateLimiter := ratelimiter.NewRedis(redisClient, cfg.RateLimiter.RedisKeyPrefix)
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
	loginIPRule := ratelimiter.Rule{
		Class: "auth_login_ip",
		Rate:  float64(cfg.RateLimiter.Auth.LoginIPPerMinute) / 60,
		Burst: cfg.RateLimiter.Auth.LoginIPBurst,
	}
	loginKeyRule := ratelimiter.Rule{
		Class: "auth_login_key",
		Rate:  float64(cfg.RateLimiter.Auth.LoginKeyPerMinute) / 60,
		Burst: cfg.RateLimiter.Auth.LoginKeyBurst,
	}
	registerIPRule := ratelimiter.Rule{
		Class: "auth_register_ip",
		Rate:  float64(cfg.RateLimiter.Auth.RegisterIPPerMinute) / 60,
		Burst: cfg.RateLimiter.Auth.RegisterIPBurst,
	}
	refreshIPRule := ratelimiter.Rule{
		Class: "auth_refresh_ip",
		Rate:  float64(cfg.RateLimiter.Auth.RefreshIPPerMinute) / 60,
		Burst: cfg.RateLimiter.Auth.RefreshIPBurst,
	}

	noAuthStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.Timeout(3*time.Second),
	)

	authStack := middleware.CreateStack(
		middleware.Logger,
		middleware.Recovery,
		middleware.Metrics,
		middleware.Timeout(3*time.Second),
		middleware.Auth(jwtProvider),
	)

	userHandlerWith := func(rule ratelimiter.Rule, next http.Handler) http.Handler {
		return authStack(middleware.LimitUser(rateLimiter, rule)(next))
	}

	router.Handle(
		"POST /login",
		noAuthStack(
			middleware.LimitIP(rateLimiter, loginIPRule)(
				middleware.LimitLoginKey(rateLimiter, loginKeyRule)(http.HandlerFunc(userHandler.Login)),
			),
		),
	)
	router.Handle(
		"POST /register",
		noAuthStack(middleware.LimitIP(rateLimiter, registerIPRule)(http.HandlerFunc(userHandler.Create))),
	)
	router.Handle(
		"POST /refresh",
		noAuthStack(middleware.LimitIP(rateLimiter, refreshIPRule)(http.HandlerFunc(userHandler.Refresh))),
	)

	router.Handle("GET /me", userHandlerWith(readRule, http.HandlerFunc(userHandler.Me)))
	router.Handle("POST /logout", userHandlerWith(writeRule, http.HandlerFunc(userHandler.Logout)))
	router.Handle("PUT /updatelogin", userHandlerWith(writeRule, http.HandlerFunc(userHandler.UpdateLogin)))
	router.Handle("PUT /updatepassword", userHandlerWith(writeRule, http.HandlerFunc(userHandler.UpdatePassword)))
	router.Handle("DELETE /{id}", userHandlerWith(writeRule, http.HandlerFunc(userHandler.Delete)))

	httpServer := &http.Server{
		Addr:    ":" + cfg.RestPort,
		Handler: router,
	}
	metricsServer := metrics.NewServer(":" + cfg.MetricsPort)

	grpcServer := grpc.NewServer(
		grpc.UnaryInterceptor(middleware.GRPCUnaryLogger()),
	)
	userGRPC := handler.NewUserGRPCHandler(userService)
	pb.RegisterUserServiceServer(grpcServer, userGRPC)

	return &App{
		httpServer:       httpServer,
		metricsServer:    metricsServer,
		grpcServer:       grpcServer,
		grpcPort:         cfg.GrpcPort,
		db:               db,
		redis:            redisClient,
		eventProducer:    eventProducer,
		outboxDispatcher: outboxDispatcher,
		outboxCtx:        outboxCtx,
		outboxCancel:     outboxCancel,
		outboxDone:       make(chan struct{}),
	}, nil
}

func (a *App) Run() error {
	go func() {
		defer close(a.outboxDone)
		a.outboxDispatcher.Run(a.outboxCtx)
	}()

	errChan := make(chan error, 3)

	go func() {
		err := a.httpServer.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errChan <- fmt.Errorf("HTTP serve error: %w", err)
			return
		}
		errChan <- nil
	}()

	go func() {
		err := a.metricsServer.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errChan <- fmt.Errorf("metrics HTTP serve error: %w", err)
			return
		}
		errChan <- nil
	}()

	go func() {
		grpcListener, err := net.Listen("tcp", ":"+a.grpcPort)
		if err != nil {
			errChan <- fmt.Errorf("gRPC listener error: %w", err)
			return
		}

		err = a.grpcServer.Serve(grpcListener)
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			errChan <- fmt.Errorf("gRPC serve error: %w", err)
			return
		}
		errChan <- nil
	}()

	if err := <-errChan; err != nil {
		return err
	}

	return <-errChan
}

func (a *App) Shutdown(ctx context.Context) {
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()

		if err := a.httpServer.Shutdown(ctx); err != nil {
			slog.Error("http_server_shutdown_failed", "error", err)
			if closeErr := a.httpServer.Close(); closeErr != nil {
				slog.Error("http_server_force_close_failed", "error", closeErr)
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

		if err := a.metricsServer.Shutdown(ctx); err != nil {
			slog.Error("metrics_server_shutdown_failed", "error", err)
			if closeErr := a.metricsServer.Close(); closeErr != nil {
				slog.Error("metrics_server_force_close_failed", "error", closeErr)
			}
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()

		stopped := make(chan struct{})
		go func() {
			a.grpcServer.GracefulStop()
			close(stopped)
		}()

		select {
		case <-stopped:
		case <-ctx.Done():
			slog.Error("grpc_graceful_stop_timeout", "error", ctx.Err())
			a.grpcServer.Stop()
			<-stopped
		}
	}()

	wg.Wait()

	if a.outboxCancel != nil {
		a.outboxCancel()
	}

	select {
	case <-a.outboxDone:
	case <-ctx.Done():
		slog.Error("outbox_dispatcher_shutdown_timeout", "error", ctx.Err())
	}

	if err := a.eventProducer.Close(); err != nil {
		slog.Error("kafka_producer_close_failed", "error", err)
	}

	if err := a.redis.Close(); err != nil {
		slog.Error("redis_client_close_failed", "error", err)
	}

	a.db.Close()
}

func SetupDB(user, pwd, host, port, dbName string) (*pgxpool.Pool, error) {
	dbUrl := fmt.Sprintf("postgres://%s:%s@%s:%s/%s", user, pwd, host, port, dbName)

	poolCfg, err := pgxpool.ParseConfig(dbUrl)
	if err != nil {
		return nil, fmt.Errorf("failed to parse db config: %w", err)
	}

	poolCfg.MaxConns = 25
	poolCfg.MinConns = 5
	poolCfg.MaxConnLifetime = 5 * time.Minute

	pool, err := pgxpool.NewWithConfig(context.Background(), poolCfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create db object: %w", err)
	}

	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to connect to the database: %w", err)
	}

	return pool, nil
}

func SetupRedis(host, port, password string, db int) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", host, port),
		Password: password,
		DB:       db,
	})
	client.AddHook(metrics.NewRedisHook())

	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to redis %s:%s: %w", host, port, err)
	}

	return client, nil
}
