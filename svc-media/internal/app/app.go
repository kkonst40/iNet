package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kkonst40/svc-media/internal/api/limit/ratelimiter"
	mediaservice "github.com/kkonst40/svc-media/internal/service/media"
)

type App struct {
	server          *http.Server
	metricsServer   *http.Server
	rateLimiter     *ratelimiter.IPRateLimiter
	mediaService    *mediaservice.Service
	cleanupInterval time.Duration
	db              *pgxpool.Pool
}

func (a *App) Run(ctx context.Context) error {
	go a.cleanupLoop(ctx)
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

	a.rateLimiter.Stop()
	a.db.Close()
}

func (a *App) cleanupLoop(ctx context.Context) {
	ticker := time.NewTicker(a.cleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.mediaService.Cleanup(ctx)
		}
	}
}
