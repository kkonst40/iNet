package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kkonst40/svc-profile/internal/service/eventbus"
	outboxservice "github.com/kkonst40/svc-profile/internal/service/outbox"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
)

type App struct {
	server           *http.Server
	metricsServer    *http.Server
	grpcServer       *grpc.Server
	grpcPort         string
	eventConsumer    *eventbus.Consumer
	consumerDone     chan struct{}
	eventProducer    *eventbus.Producer
	outboxDispatcher *outboxservice.Dispatcher
	outboxCtx        context.Context
	outboxCancel     context.CancelFunc
	outboxDone       chan struct{}
	redisClient      *redis.Client
	grpcConn         *grpc.ClientConn
	db               *pgxpool.Pool
}

func (a *App) Run(ctx context.Context) error {
	go func() {
		defer close(a.consumerDone)
		a.eventConsumer.Run(ctx)
	}()

	a.outboxDone = make(chan struct{})
	go func() {
		defer close(a.outboxDone)
		a.outboxDispatcher.Run(a.outboxCtx)
	}()

	errCh := make(chan error, 3)

	go func() {
		err := a.server.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("HTTP serve error: %w", err)
			return
		}
		errCh <- nil
	}()

	go func() {
		err := a.metricsServer.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("metrics HTTP serve error: %w", err)
			return
		}
		errCh <- nil
	}()

	go func() {
		listener, err := net.Listen("tcp", ":"+a.grpcPort)
		if err != nil {
			errCh <- fmt.Errorf("gRPC listener error: %w", err)
			return
		}

		err = a.grpcServer.Serve(listener)
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			errCh <- fmt.Errorf("gRPC serve error: %w", err)
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		return nil
	case err := <-errCh:
		return err
	}
}

func (a *App) Shutdown(ctx context.Context) {
	if err := a.server.Shutdown(ctx); err != nil {
		slog.Error("server_shutdown_failed", "error", err)
	}
	if err := a.metricsServer.Shutdown(ctx); err != nil {
		slog.Error("metrics_server_shutdown_failed", "error", err)
	}

	stopped := make(chan struct{})
	go func() {
		a.grpcServer.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
	case <-ctx.Done():
		slog.Error("grpc_shutdown_failed", "error", ctx.Err())
		a.grpcServer.Stop()
		<-stopped
	}

	select {
	case <-a.consumerDone:
	case <-ctx.Done():
		slog.Error("event_consumer_shutdown_failed", "error", ctx.Err())
	}

	if a.outboxCancel != nil {
		a.outboxCancel()
	}
	if a.outboxDone != nil {
		select {
		case <-a.outboxDone:
		case <-ctx.Done():
			slog.Error("outbox_shutdown_failed", "error", ctx.Err())
		}
	}
	if a.eventProducer != nil {
		if err := a.eventProducer.Close(); err != nil {
			slog.Error("event_producer_close_failed", "error", err)
		}
	}

	if err := a.redisClient.Close(); err != nil {
		slog.Error("redis_close_failed", "error", err)
	}

	if err := a.grpcConn.Close(); err != nil {
		slog.Error("grpc_connection_close_failed", "error", err)
	}

	a.db.Close()
}
