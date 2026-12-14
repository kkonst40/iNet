package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"time"
	"uuid"

	"github.com/kkonst40/svc-profile/internal/app"
	"github.com/kkonst40/svc-profile/internal/config"
	"github.com/kkonst40/svc-profile/internal/domain/model"
	"github.com/kkonst40/svc-profile/internal/observability/logger"
	"github.com/kkonst40/svc-profile/internal/repo"
	"github.com/kkonst40/svc-profile/internal/service/avatar"
	"github.com/kkonst40/svc-profile/internal/service/storage"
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

	batchSize := flag.Int("batch-size", 100, "number of profiles processed per page")
	flag.Parse()
	if *batchSize <= 0 {
		fmt.Fprintln(os.Stderr, "batch-size must be greater than zero")
		os.Exit(1)
	}

	db, err := app.SetupDB(cfg.DB.User, cfg.DB.Password, cfg.DB.Host, cfg.DB.Port, cfg.DB.DBName)
	if err != nil {
		slog.Error("database_connection_failed", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	photos, err := storage.NewS3(cfg)
	if err != nil {
		slog.Error("photo_storage_create_failed", "error", err)
		os.Exit(1)
	}

	bucketCtx, bucketCancel := context.WithTimeout(context.Background(), 30*time.Second)
	err = photos.EnsureBucket(bucketCtx)
	bucketCancel()
	if err != nil {
		slog.Error("photo_storage_ensure_failed", "error", err)
		os.Exit(1)
	}

	generator := avatar.New(avatar.Config{
		Size:               cfg.Avatar.Size,
		JPEGQuality:        cfg.Avatar.JPEGQuality,
		MaxSourcePixels:    cfg.Avatar.MaxSourcePixels,
		MaxSourceDimension: cfg.Avatar.MaxSourceDimension,
	})
	profileRepo := repo.New(db, photos.PublicURL)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var (
		processed int
		failed    int
		after     uuid.UUID
	)

	for {
		items, err := profileRepo.ListMissingThumbnails(ctx, after, *batchSize)
		if err != nil {
			slog.Error("list_missing_thumbnails_failed", "error", err)
			os.Exit(1)
		}
		if len(items) == 0 {
			break
		}

		for _, item := range items {
			if ctx.Err() != nil {
				break
			}

			itemCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			err := backfillOne(itemCtx, item, profileRepo, photos, generator)
			cancel()

			if err != nil {
				failed++
				slog.Error(
					"avatar_backfill_failed",
					"user_id", item.UserID,
					"photo_key", item.PhotoKey,
					"error", err,
				)
				continue
			}
			processed++
		}

		after = items[len(items)-1].UserID
		if ctx.Err() != nil {
			break
		}
	}

	slog.Info(
		"avatar_backfill_finished",
		"processed", processed,
		"failed", failed,
	)
	if ctx.Err() != nil {
		os.Exit(1)
	}
	if failed > 0 {
		os.Exit(1)
	}
}

func backfillOne(
	ctx context.Context,
	item model.PhotoBackfillItem,
	profileRepo *repo.Repo,
	photos storage.PhotoStorage,
	generator *avatar.Generator,
) error {
	data, err := photos.Get(ctx, item.PhotoKey)
	if err != nil {
		return fmt.Errorf("read original photo: %w", err)
	}

	thumb, err := generator.Generate(data)
	if err != nil {
		return fmt.Errorf("generate avatar: %w", err)
	}

	thumbKey := thumbnailKey(item.PhotoKey, thumb.Ext)
	if err := photos.Put(ctx, thumbKey, thumb.Data, thumb.ContentType); err != nil {
		return fmt.Errorf("store avatar: %w", err)
	}

	updated, err := profileRepo.SetPhotoThumbKeyIfPhotoMatches(
		ctx,
		item.UserID,
		item.PhotoKey,
		thumbKey,
	)
	if err != nil {
		cleanupObject(ctx, photos, thumbKey)
		return fmt.Errorf("save avatar key: %w", err)
	}
	if !updated {
		cleanupObject(ctx, photos, thumbKey)
		slog.Debug(
			"avatar_backfill_skipped",
			"user_id", item.UserID,
			"reason", "photo changed or avatar already exists",
		)
		return nil
	}

	slog.Debug(
		"avatar_backfilled",
		"user_id", item.UserID,
		"photo_key", item.PhotoKey,
		"thumb_key", thumbKey,
	)

	return nil
}

func thumbnailKey(photoKey, thumbExt string) string {
	ext := path.Ext(photoKey)
	base := strings.TrimSuffix(photoKey, ext)
	return base + "_avatar" + thumbExt
}

func cleanupObject(ctx context.Context, photos storage.PhotoStorage, key string) {
	if err := photos.Delete(ctx, key); err != nil {
		slog.Error("avatar_backfill_cleanup_failed", "key", key, "error", err)
	}
}
