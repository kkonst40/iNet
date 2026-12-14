//go:build integration

package integration_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/kkonst40/svc-media/internal/domain/model"
	mediarepo "github.com/kkonst40/svc-media/internal/repository/media"
	"github.com/kkonst40/svc-media/migrations"
	"github.com/pressly/goose/v3"
)

// These tests require a PostgreSQL instance available through
// TEST_DATABASE_URL, for example:
//
//	TEST_DATABASE_URL=postgres://media_test:media_test@localhost:5436/media_test?sslmode=disable go test -tags=integration ./internal/integration
func TestAttachAndDetachLifecycle(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()

	repo := mediarepo.New(pool)
	ownerID := uuid.NewV7()
	postID := uuid.NewV7()
	asset := newAsset(ownerID)

	if err := repo.Create(ctx, &asset); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	attached, err := repo.Attach(
		ctx,
		[]uuid.UUID{asset.ID},
		ownerID,
		model.PurposePost,
		"post",
		postID,
		false,
	)
	if err != nil {
		t.Fatalf("Attach() error = %v", err)
	}
	if len(attached) != 1 || attached[0].Status != model.StatusAttached {
		t.Fatalf("attached = %+v", attached)
	}
	if attached[0].ExpiresAt != nil {
		t.Fatalf("attached asset expiry = %v, want nil", attached[0].ExpiresAt)
	}

	orphaned, err := repo.Detach(ctx, "post", postID)
	if err != nil {
		t.Fatalf("Detach() error = %v", err)
	}
	if len(orphaned) != 1 || orphaned[0].ID != asset.ID {
		t.Fatalf("orphaned = %+v", orphaned)
	}
	if orphaned[0].Status != model.StatusDeleting {
		t.Fatalf("detached status = %s, want deleting", orphaned[0].Status)
	}

	stored, err := repo.Get(ctx, asset.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if stored.Status != model.StatusDeleting {
		t.Fatalf("stored status = %s, want deleting", stored.Status)
	}

	if err := repo.Delete(ctx, asset.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := repo.Get(ctx, asset.ID); err == nil {
		t.Fatal("Get() after Delete() succeeded")
	}
}

func TestAttachRejectsAnotherOwnersAsset(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()

	repo := mediarepo.New(pool)
	asset := newAsset(uuid.NewV7())

	if err := repo.Create(ctx, &asset); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	_, err := repo.Attach(
		ctx,
		[]uuid.UUID{asset.ID},
		uuid.NewV7(),
		model.PurposePost,
		"post",
		uuid.NewV7(),
		false,
	)
	if err == nil {
		t.Fatal("Attach() with another owner succeeded")
	}
}

func TestLinkAllowsForwardedChatMediaAndRejectsPostMedia(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()

	repo := mediarepo.New(pool)
	ownerID := uuid.NewV7()
	chatAsset := newAsset(ownerID)
	chatAsset.Purpose = model.PurposeChat
	chatAsset.Visibility = model.VisibilityPrivate
	chatAsset.Bucket = "media-private"

	if err := repo.Create(ctx, &chatAsset); err != nil {
		t.Fatalf("Create(chat) error = %v", err)
	}

	linked, err := repo.Link(ctx, []uuid.UUID{chatAsset.ID}, "chat_message", uuid.NewV7())
	if err != nil {
		t.Fatalf("Link(chat) error = %v", err)
	}
	if len(linked) != 1 || linked[0].Status != model.StatusAttached {
		t.Fatalf("linked = %+v", linked)
	}

	postAsset := newAsset(ownerID)
	if err := repo.Create(ctx, &postAsset); err != nil {
		t.Fatalf("Create(post) error = %v", err)
	}

	if _, err := repo.Link(ctx, []uuid.UUID{postAsset.ID}, "chat_message", uuid.NewV7()); err == nil {
		t.Fatal("Link(post media) succeeded")
	}
}

func TestCleanupCandidatesIncludesExpiredPending(t *testing.T) {
	pool := setupDB(t)
	ctx := context.Background()

	repo := mediarepo.New(pool)
	asset := newAsset(uuid.NewV7())
	expired := time.Now().Add(-time.Hour)
	asset.ExpiresAt = &expired

	if err := repo.Create(ctx, &asset); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	candidates, err := repo.CleanupCandidates(ctx, time.Now(), 10)
	if err != nil {
		t.Fatalf("CleanupCandidates() error = %v", err)
	}
	if len(candidates) != 1 || candidates[0].ID != asset.ID {
		t.Fatalf("candidates = %+v", candidates)
	}

	claimed, err := repo.ClaimForCleanup(ctx, asset.ID, time.Now())
	if err != nil {
		t.Fatalf("ClaimForCleanup() error = %v", err)
	}
	if !claimed {
		t.Fatal("ClaimForCleanup() = false, want true")
	}

	if _, err := repo.Attach(
		ctx,
		[]uuid.UUID{asset.ID},
		asset.OwnerID,
		model.PurposePost,
		"post",
		uuid.NewV7(),
		false,
	); err == nil {
		t.Fatal("Attach() of an expired asset succeeded")
	}
}

func setupDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	if parsed, err := url.Parse(dsn); err == nil && strings.HasSuffix(parsed.Path, "/app_db") {
		t.Fatal("refusing to run media integration tests against app_db; use a dedicated database")
	}

	if err := applyMigrations(dsn); err != nil {
		t.Fatalf("apply migrations: %v", err)
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect to database: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := pool.Exec(
		context.Background(),
		`TRUNCATE TABLE media_links, media_assets`,
	); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `TRUNCATE TABLE media_links, media_assets`)
	})

	return pool
}

func applyMigrations(dsn string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer func() {
		_ = db.Close()
	}()
	db.SetMaxOpenConns(1)

	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		return err
	}

	_, err = provider.Up(context.Background())
	return err
}

func newAsset(ownerID uuid.UUID) model.Asset {
	expiresAt := time.Now().Add(24 * time.Hour)

	return model.Asset{
		ID:               uuid.NewV7(),
		OwnerID:          ownerID,
		Purpose:          model.PurposePost,
		Visibility:       model.VisibilityPublic,
		Kind:             model.KindImage,
		FileName:         "photo.jpg",
		Bucket:           "media-public",
		ObjectKey:        ownerID.String() + "/photo.jpg",
		ThumbKey:         ownerID.String() + "/photo_thumb.jpg",
		ContentType:      "image/jpeg",
		SizeBytes:        1024,
		ThumbContentType: "image/jpeg",
		ThumbSizeBytes:   128,
		Width:            800,
		Height:           600,
		Status:           model.StatusPending,
		CreatedAt:        time.Now(),
		ExpiresAt:        &expiresAt,
	}
}
