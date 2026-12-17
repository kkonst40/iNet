package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kkonst40/svc-feed/internal/api/limit/ratelimiter"
	"github.com/kkonst40/svc-feed/internal/service/eventbus"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
)

type App struct {
	server        *http.Server
	metricsServer *http.Server
	eventConsumer *eventbus.Consumer
	consumerDone  chan struct{}
	rateLimiter   *ratelimiter.IPRateLimiter
	redisClient   *redis.Client
	grpcConn      *grpc.ClientConn
	db            *pgxpool.Pool
}

func (a *App) Run(ctx context.Context) error {
	go func() {
		defer close(a.consumerDone)
		a.eventConsumer.Run(ctx)
	}()

	go func() {
		if err := a.metricsServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("metrics_server_failed", "error", err)
		}
	}()

	if err := a.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return fmt.Errorf("HTTP serve error: %w", err)
	}

	return nil
}

func (a *App) Shutdown(ctx context.Context) {
	if err := a.server.Shutdown(ctx); err != nil {
		slog.Error("server_shutdown_failed", "error", err)
	}
	if err := a.metricsServer.Shutdown(ctx); err != nil {
		slog.Error("metrics_server_shutdown_failed", "error", err)
	}

	select {
	case <-a.consumerDone:
	case <-ctx.Done():
		slog.Error("event_consumer_shutdown_failed", "error", ctx.Err())
	}

	a.rateLimiter.Stop()

	if err := a.redisClient.Close(); err != nil {
		slog.Error("redis_close_failed", "error", err)
	}

	if err := a.grpcConn.Close(); err != nil {
		slog.Error("grpc_connection_close_failed", "error", err)
	}

	a.db.Close()
}
