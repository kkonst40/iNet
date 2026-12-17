package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kkonst40/svc-sso/internal/app"
	"github.com/kkonst40/svc-sso/internal/config"
	"github.com/kkonst40/svc-sso/internal/observability/logger"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config loading failed: %v\n", err)
		os.Exit(1)
	}

	log, err := logger.New(cfg.Env, cfg.LogLevel, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "logger initialization failed: %v\n", err)
		os.Exit(1)
	}
	slog.SetDefault(log)

	slog.Info(
		"application_starting",
		"listen_addr", ":"+cfg.RestPort,
		"grpc_addr", ":"+cfg.GrpcPort,
		"metrics_addr", ":"+cfg.MetricsPort,
	)

	application, err := app.New(cfg)
	if err != nil {
		slog.Error("application_create_failed", "error", err)
		os.Exit(1)
	}

	appCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runErrCh := make(chan error, 1)
	go func() {
		runErrCh <- application.Run()
	}()

	exitCode := 0
	runFinished := false

	select {
	case <-appCtx.Done():
		slog.Info("application_shutdown_started")
	case err := <-runErrCh:
		runFinished = true
		if err != nil {
			slog.Error("application_run_failed", "error", err)
			exitCode = 1
		}
	}

	// Restore default signal handling so a second signal can force exit
	// if the graceful shutdown hangs.
	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	application.Shutdown(shutdownCtx)

	if !runFinished {
		select {
		case err := <-runErrCh:
			if err != nil {
				slog.Error("application_run_failed", "error", err)
				exitCode = 1
			}
		case <-shutdownCtx.Done():
			slog.Error("application_shutdown_timeout", "error", shutdownCtx.Err())
			exitCode = 1
		}
	}

	slog.Info("application_shutdown_finished")

	if exitCode != 0 {
		os.Exit(exitCode)
	}
}
