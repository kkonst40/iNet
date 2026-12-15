//go:build integration

package integration_test

import (
	"context"
	"database/sql"
	"log"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/kkonst40/svc-media/internal/domain/model"
	mediarepo "github.com/kkonst40/svc-media/internal/repository/media"
	"github.com/kkonst40/svc-media/migrations"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

var (
	testPool    *pgxpool.Pool
	pgContainer *postgres.PostgresContainer
)

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var err error
	pgContainer, err = postgres.Run(
		ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("media_test"),
		postgres.WithUsername("media_test"),
		postgres.WithPassword("media_test"),
		postgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Fatalf("start postgres container: %v", err)
	}

	dsn, err := pgContainer.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		log.Fatalf("postgres connection string: %v", err)
	}

	if err := applyMigrations(ctx, dsn); err != nil {
		log.Fatalf("apply media migrations: %v", err)
	}

	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("create postgres pool: %v", err)
	}

	code := m.Run()

	testPool.Close()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	if err := pgContainer.Terminate(shutdownCtx); err != nil {
		log.Printf("terminate postgres container: %v", err)
	}

	os.Exit(code)
}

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

	if _, err := testPool.Exec(
		context.Background(),
		`TRUNCATE TABLE media_links, media_assets`,
	); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}

	return testPool
}

func applyMigrations(ctx context.Context, dsn string) error {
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

	_, err = provider.Up(ctx)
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
