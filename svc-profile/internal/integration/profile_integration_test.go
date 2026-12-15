//go:build integration

package integration_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/segmentio/kafka-go"
	tckafka "github.com/testcontainers/testcontainers-go/modules/kafka"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/kkonst40/svc-profile/internal/config"
	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
	"github.com/kkonst40/svc-profile/internal/domain/event"
	"github.com/kkonst40/svc-profile/internal/domain/model"
	profilerepo "github.com/kkonst40/svc-profile/internal/repo"
	outboxrepo "github.com/kkonst40/svc-profile/internal/repo/outbox"
	"github.com/kkonst40/svc-profile/internal/service/eventbus"
	outboxservice "github.com/kkonst40/svc-profile/internal/service/outbox"
	profileservice "github.com/kkonst40/svc-profile/internal/service/profile"
	"github.com/kkonst40/svc-profile/migrations"
)

const userEventsTopic = "user-events"

var (
	testPool       *pgxpool.Pool
	testBrokers    []string
	kafkaContainer *tckafka.KafkaContainer
	pgContainer    *postgres.PostgresContainer
)

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var err error
	pgContainer, err = postgres.Run(
		ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("profile_test"),
		postgres.WithUsername("profile_test"),
		postgres.WithPassword("profile_test"),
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
		log.Fatalf("apply profile migrations: %v", err)
	}

	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("create postgres pool: %v", err)
	}

	kafkaContainer, err = tckafka.Run(
		ctx,
		"confluentinc/confluent-local:7.5.0",
		tckafka.WithClusterID("profile-integration"),
	)
	if err != nil {
		log.Fatalf("start kafka container: %v", err)
	}

	testBrokers, err = kafkaContainer.Brokers(ctx)
	if err != nil {
		log.Fatalf("get kafka brokers: %v", err)
	}
	for _, topic := range []string{userEventsTopic, event.TopicProfileEvents} {
		if err := createTopic(ctx, testBrokers[0], topic); err != nil {
			log.Fatalf("create kafka topic %q: %v", topic, err)
		}
	}

	code := m.Run()

	testPool.Close()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	if err := kafkaContainer.Terminate(shutdownCtx); err != nil {
		log.Printf("terminate kafka container: %v", err)
	}
	if err := pgContainer.Terminate(shutdownCtx); err != nil {
		log.Printf("terminate postgres container: %v", err)
	}

	os.Exit(code)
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

func createTopic(ctx context.Context, broker, topic string) error {
	conn, err := kafka.DialContext(ctx, "tcp", broker)
	if err != nil {
		return fmt.Errorf("dial kafka: %w", err)
	}
	defer func() {
		_ = conn.Close()
	}()

	err = conn.CreateTopics(kafka.TopicConfig{
		Topic:             topic,
		NumPartitions:     1,
		ReplicationFactor: 1,
	})
	if err != nil && !errors.Is(err, kafka.TopicAlreadyExists) {
		return fmt.Errorf("create topic %q: %w", topic, err)
	}

	deadline := time.Now().Add(30 * time.Second)
	for {
		partitions, err := conn.ReadPartitions(topic)
		if err == nil && len(partitions) > 0 {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("wait for topic %q metadata: %w", topic, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func kafkaConfig(t *testing.T) *config.Config {
	t.Helper()

	host, port, err := net.SplitHostPort(testBrokers[0])
	if err != nil {
		t.Fatalf("parse kafka broker %q: %v", testBrokers[0], err)
	}

	return &config.Config{
		Kafka: config.KafkaConfig{
			Host: host,
			Port: port,
		},
	}
}

func newProfileRepo() *profilerepo.Repo {
	return profilerepo.New(testPool, func(key string) string {
		return "/media/" + key
	})
}

func truncateProfileTables(t *testing.T) {
	t.Helper()

	if _, err := testPool.Exec(context.Background(), "TRUNCATE profiles, profile_outbox"); err != nil {
		t.Fatalf("truncate profile tables: %v", err)
	}
}

func uniqueLogin(prefix string) string {
	suffix := uuid.New().String()[:8]
	maxPrefixLen := 20 - 1 - len(suffix)
	if len(prefix) > maxPrefixLen {
		prefix = prefix[:maxPrefixLen]
	}

	return prefix + "_" + suffix
}

func createProfile(t *testing.T, profileRepo *profilerepo.Repo, userID uuid.UUID, login string) model.Profile {
	t.Helper()

	profile, err := profileRepo.CreateIfNotExists(context.Background(), &model.Profile{
		UserID:   userID,
		Login:    login,
		Nickname: login,
	})
	if err != nil {
		t.Fatalf("CreateIfNotExists() error = %v", err)
	}

	return profile
}

func waitFor(t *testing.T, timeout time.Duration, condition func() bool, message string) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}

	t.Fatal(message)
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()

	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}

	return data
}

func TestProfileRepositoryReadsAndPhotoKeys(t *testing.T) {
	ctx := context.Background()
	truncateProfileTables(t)

	profileRepo := newProfileRepo()

	userID := uuid.NewV7()
	login := uniqueLogin("alice")
	created := createProfile(t, profileRepo, userID, login)

	if created.UserID != userID || created.Login != login || created.Nickname != login {
		t.Fatalf("created profile = %+v", created)
	}
	if created.Revision != 0 || created.SourceLoginVersion != 0 {
		t.Fatalf("created revisions = %d/%d, want 0/0", created.Revision, created.SourceLoginVersion)
	}

	existing, err := profileRepo.CreateIfNotExists(ctx, &model.Profile{
		UserID:   userID,
		Login:    "other_login",
		Nickname: "Other",
	})
	if err != nil {
		t.Fatalf("second CreateIfNotExists() error = %v", err)
	}
	if existing.Login != login || existing.Nickname != login {
		t.Fatalf("CreateIfNotExists() overwrote existing profile: %+v", existing)
	}

	byID, err := profileRepo.GetByID(ctx, userID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if byID.UserID != userID || byID.Login != login {
		t.Fatalf("GetByID() = %+v", byID)
	}

	if _, err := profileRepo.GetByID(ctx, uuid.New()); !errors.Is(err, errs.ErrProfileNotFound) {
		t.Fatalf("GetByID(unknown) error = %v, want ErrProfileNotFound", err)
	}

	byLogin, err := profileRepo.GetByLogin(ctx, login)
	if err != nil {
		t.Fatalf("GetByLogin() error = %v", err)
	}
	if byLogin.UserID != userID {
		t.Fatalf("GetByLogin() user ID = %s, want %s", byLogin.UserID, userID)
	}

	if _, err := profileRepo.GetByLogin(ctx, "missing_"+login); !errors.Is(err, errs.ErrProfileNotFound) {
		t.Fatalf("GetByLogin(unknown) error = %v, want ErrProfileNotFound", err)
	}

	secondID := uuid.NewV7()
	secondLogin := uniqueLogin("bob")
	createProfile(t, profileRepo, secondID, secondLogin)

	photoKey := "users/" + secondID.String() + "/photo.jpg"
	thumbKey := "users/" + secondID.String() + "/photo_avatar.jpg"
	withPhoto, err := profileRepo.SetPhotoKeys(ctx, secondID, &photoKey, &thumbKey)
	if err != nil {
		t.Fatalf("SetPhotoKeys() error = %v", err)
	}
	if withPhoto.Revision != 1 {
		t.Fatalf("revision after SetPhotoKeys() = %d, want 1", withPhoto.Revision)
	}
	if withPhoto.PhotoKey == nil || *withPhoto.PhotoKey != photoKey {
		t.Fatalf("PhotoKey = %v, want %q", withPhoto.PhotoKey, photoKey)
	}
	if withPhoto.PhotoThumbKey == nil || *withPhoto.PhotoThumbKey != thumbKey {
		t.Fatalf("PhotoThumbKey = %v, want %q", withPhoto.PhotoThumbKey, thumbKey)
	}

	var (
		eventType  string
		messageKey string
		payload    []byte
		published  bool
	)
	if err := testPool.QueryRow(ctx, `
		SELECT event_type, message_key, payload, published_at IS NOT NULL
		FROM profile_outbox
		WHERE message_key = $1
	`, event.ProfileUpdatedMessageKey(secondID)).Scan(
		&eventType,
		&messageKey,
		&payload,
		&published,
	); err != nil {
		t.Fatalf("query profile outbox: %v", err)
	}
	if eventType != string(event.TypeProfileUpdated) {
		t.Fatalf("event type = %q, want %q", eventType, event.TypeProfileUpdated)
	}
	if published {
		t.Fatal("outbox event is already published, want pending")
	}
	var updatedPayload event.ProfileUpdatedPayload
	if err := json.Unmarshal(payload, &updatedPayload); err != nil {
		t.Fatalf("unmarshal outbox payload: %v", err)
	}
	if updatedPayload.UserID != secondID ||
		updatedPayload.Login != secondLogin ||
		updatedPayload.Nickname != secondLogin ||
		updatedPayload.AvatarURL != "/media/"+thumbKey ||
		updatedPayload.Revision != 1 {
		t.Fatalf("outbox payload = %+v", updatedPayload)
	}

	missingID := uuid.New()
	byIDs, err := profileRepo.GetByIDs(ctx, []uuid.UUID{userID, secondID, missingID})
	if err != nil {
		t.Fatalf("GetByIDs() error = %v", err)
	}
	if len(byIDs) != 2 || byIDs[userID].Login != login || byIDs[secondID].Nickname != secondLogin {
		t.Fatalf("GetByIDs() = %+v", byIDs)
	}
	if _, ok := byIDs[missingID]; ok {
		t.Fatal("GetByIDs() returned a missing profile")
	}

	emptyByIDs, err := profileRepo.GetByIDs(ctx, nil)
	if err != nil || len(emptyByIDs) != 0 {
		t.Fatalf("GetByIDs(nil) = %+v, error = %v", emptyByIDs, err)
	}

	byLogins, err := profileRepo.GetByLogins(ctx, []string{login, secondLogin, "missing"})
	if err != nil {
		t.Fatalf("GetByLogins() error = %v", err)
	}
	if len(byLogins) != 2 || byLogins[login].UserID != userID || byLogins[secondLogin].UserID != secondID {
		t.Fatalf("GetByLogins() = %+v", byLogins)
	}

	avatars, err := profileRepo.GetAvatarKeysByIDs(ctx, []uuid.UUID{userID, secondID, missingID})
	if err != nil {
		t.Fatalf("GetAvatarKeysByIDs() error = %v", err)
	}
	if len(avatars) != 1 || avatars[secondID] != thumbKey {
		t.Fatalf("GetAvatarKeysByIDs() = %+v", avatars)
	}
}

func TestUpdateProfileWritesOutboxOnlyOnNicknameChange(t *testing.T) {
	ctx := context.Background()
	truncateProfileTables(t)

	profileRepo := newProfileRepo()
	userID := uuid.NewV7()
	login := uniqueLogin("update")
	createProfile(t, profileRepo, userID, login)

	bio := "Backend developer"
	birthDate := time.Date(2000, 1, 31, 0, 0, 0, 0, time.UTC)

	unchanged, err := profileRepo.UpdateWithOutbox(ctx, userID, login, &bio, &birthDate)
	if err != nil {
		t.Fatalf("UpdateWithOutbox() without nickname change error = %v", err)
	}
	if unchanged.Revision != 0 {
		t.Fatalf("revision without nickname change = %d, want 0", unchanged.Revision)
	}
	if unchanged.Bio == nil || *unchanged.Bio != bio {
		t.Fatalf("bio = %v, want %q", unchanged.Bio, bio)
	}
	if unchanged.BirthDate == nil || unchanged.BirthDate.Format("2006-01-02") != "2000-01-31" {
		t.Fatalf("birth date = %v, want 2000-01-31", unchanged.BirthDate)
	}

	var count int
	if err := testPool.QueryRow(ctx, `
		SELECT count(*) FROM profile_outbox WHERE message_key = $1
	`, event.ProfileUpdatedMessageKey(userID)).Scan(&count); err != nil {
		t.Fatalf("count outbox rows: %v", err)
	}
	if count != 0 {
		t.Fatalf("outbox rows without nickname change = %d, want 0", count)
	}

	updated, err := profileRepo.UpdateWithOutbox(ctx, userID, "Updated Nick", &bio, &birthDate)
	if err != nil {
		t.Fatalf("UpdateWithOutbox() with nickname change error = %v", err)
	}
	if updated.Revision != 1 || updated.Nickname != "Updated Nick" {
		t.Fatalf("updated profile = %+v", updated)
	}

	var (
		eventType  string
		messageKey string
		payload    []byte
		published  bool
	)
	if err := testPool.QueryRow(ctx, `
		SELECT event_type, message_key, payload, published_at IS NOT NULL
		FROM profile_outbox
		WHERE message_key = $1
	`, event.ProfileUpdatedMessageKey(userID)).Scan(
		&eventType,
		&messageKey,
		&payload,
		&published,
	); err != nil {
		t.Fatalf("query profile outbox: %v", err)
	}
	if eventType != string(event.TypeProfileUpdated) || published {
		t.Fatalf("outbox event type = %q, published = %v", eventType, published)
	}

	var updatedPayload event.ProfileUpdatedPayload
	if err := json.Unmarshal(payload, &updatedPayload); err != nil {
		t.Fatalf("unmarshal outbox payload: %v", err)
	}
	if updatedPayload.UserID != userID ||
		updatedPayload.Login != login ||
		updatedPayload.Nickname != "Updated Nick" ||
		updatedPayload.AvatarURL != "" ||
		updatedPayload.Revision != 1 {
		t.Fatalf("outbox payload = %+v", updatedPayload)
	}

	if _, err := profileRepo.UpdateWithOutbox(ctx, uuid.New(), "Ghost", nil, nil); !errors.Is(err, errs.ErrProfileNotFound) {
		t.Fatalf("UpdateWithOutbox(unknown) error = %v, want ErrProfileNotFound", err)
	}
}

func TestApplyLoginUpdateWithOutbox(t *testing.T) {
	ctx := context.Background()
	truncateProfileTables(t)

	profileRepo := newProfileRepo()
	userID := uuid.NewV7()
	messageKey := event.ProfileUpdatedMessageKey(userID)

	if err := profileRepo.ApplyLoginUpdateWithOutbox(ctx, userID, "first_login", 3); err != nil {
		t.Fatalf("ApplyLoginUpdateWithOutbox() create error = %v", err)
	}

	profile, err := profileRepo.GetByID(ctx, userID)
	if err != nil {
		t.Fatalf("GetByID() after create error = %v", err)
	}
	if profile.Login != "first_login" || profile.Nickname != "first_login" {
		t.Fatalf("created profile = %+v", profile)
	}
	if profile.Revision != 1 || profile.SourceLoginVersion != 3 {
		t.Fatalf("created revisions = %d/%d, want 1/3", profile.Revision, profile.SourceLoginVersion)
	}

	var payload []byte
	if err := testPool.QueryRow(ctx, `
		SELECT payload FROM profile_outbox WHERE message_key = $1
	`, messageKey).Scan(&payload); err != nil {
		t.Fatalf("query created outbox event: %v", err)
	}
	createdPayload := decodeProfileUpdated(t, payload)
	if createdPayload.Login != "first_login" ||
		createdPayload.Nickname != "first_login" ||
		createdPayload.Revision != 1 {
		t.Fatalf("created outbox payload = %+v", createdPayload)
	}

	// Stale and legacy events must not overwrite the stored login.
	if err := profileRepo.ApplyLoginUpdateWithOutbox(ctx, userID, "stale_login", 2); err != nil {
		t.Fatalf("ApplyLoginUpdateWithOutbox(stale) error = %v", err)
	}
	if err := profileRepo.ApplyLoginUpdateWithOutbox(ctx, userID, "legacy_login", 0); err != nil {
		t.Fatalf("ApplyLoginUpdateWithOutbox(legacy) error = %v", err)
	}

	profile, err = profileRepo.GetByID(ctx, userID)
	if err != nil {
		t.Fatalf("GetByID() after stale updates error = %v", err)
	}
	if profile.Login != "first_login" || profile.Revision != 1 || profile.SourceLoginVersion != 3 {
		t.Fatalf("profile after stale updates = %+v", profile)
	}
	if count := outboxCount(t, messageKey); count != 1 {
		t.Fatalf("outbox rows after stale updates = %d, want 1", count)
	}

	// The same login with a newer version updates only the source version.
	if err := profileRepo.ApplyLoginUpdateWithOutbox(ctx, userID, "first_login", 4); err != nil {
		t.Fatalf("ApplyLoginUpdateWithOutbox(same login) error = %v", err)
	}
	profile, err = profileRepo.GetByID(ctx, userID)
	if err != nil {
		t.Fatalf("GetByID() after same login error = %v", err)
	}
	if profile.Revision != 1 || profile.SourceLoginVersion != 4 {
		t.Fatalf("profile after same login = %+v", profile)
	}
	if count := outboxCount(t, messageKey); count != 1 {
		t.Fatalf("outbox rows after same login = %d, want 1", count)
	}

	if err := profileRepo.ApplyLoginUpdateWithOutbox(ctx, userID, "second_login", 5); err != nil {
		t.Fatalf("ApplyLoginUpdateWithOutbox(new login) error = %v", err)
	}
	profile, err = profileRepo.GetByID(ctx, userID)
	if err != nil {
		t.Fatalf("GetByID() after rename error = %v", err)
	}
	if profile.Login != "second_login" ||
		profile.Nickname != "first_login" ||
		profile.Revision != 2 ||
		profile.SourceLoginVersion != 5 {
		t.Fatalf("profile after rename = %+v", profile)
	}
	if count := outboxCount(t, messageKey); count != 2 {
		t.Fatalf("outbox rows after rename = %d, want 2", count)
	}

	var renamedPayload []byte
	if err := testPool.QueryRow(ctx, `
		SELECT payload
		FROM profile_outbox
		WHERE message_key = $1
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`, messageKey).Scan(&renamedPayload); err != nil {
		t.Fatalf("query renamed outbox event: %v", err)
	}
	decoded := decodeProfileUpdated(t, renamedPayload)
	if decoded.Login != "second_login" ||
		decoded.Nickname != "first_login" ||
		decoded.Revision != 2 {
		t.Fatalf("renamed outbox payload = %+v", decoded)
	}

	if err := profileRepo.ApplyLoginUpdateWithOutbox(ctx, userID, "older_login", 4); err != nil {
		t.Fatalf("ApplyLoginUpdateWithOutbox(after rename stale) error = %v", err)
	}
	profile, err = profileRepo.GetByID(ctx, userID)
	if err != nil {
		t.Fatalf("GetByID() after stale rename error = %v", err)
	}
	if profile.Login != "second_login" || profile.Revision != 2 || profile.SourceLoginVersion != 5 {
		t.Fatalf("profile after stale rename = %+v", profile)
	}
}

func TestPhotoBackfillQueries(t *testing.T) {
	ctx := context.Background()
	truncateProfileTables(t)

	profileRepo := newProfileRepo()

	missingIDs := make([]uuid.UUID, 0, 3)
	for range 3 {
		userID := uuid.NewV7()
		createProfile(t, profileRepo, userID, uniqueLogin("missing"))
		photoKey := "users/" + userID.String() + "/photo.jpg"
		if _, err := profileRepo.SetPhotoKeys(ctx, userID, &photoKey, nil); err != nil {
			t.Fatalf("SetPhotoKeys() error = %v", err)
		}
		missingIDs = append(missingIDs, userID)
	}
	slices.SortFunc(missingIDs, func(a, b uuid.UUID) int {
		return compareUUID(a, b)
	})

	completeID := uuid.NewV7()
	createProfile(t, profileRepo, completeID, uniqueLogin("complete"))
	completePhoto := "users/" + completeID.String() + "/photo.jpg"
	completeThumb := "users/" + completeID.String() + "/photo_avatar.jpg"
	if _, err := profileRepo.SetPhotoKeys(ctx, completeID, &completePhoto, &completeThumb); err != nil {
		t.Fatalf("SetPhotoKeys() complete error = %v", err)
	}

	noPhotoID := uuid.NewV7()
	createProfile(t, profileRepo, noPhotoID, uniqueLogin("nophoto"))

	all, err := profileRepo.ListMissingThumbnails(ctx, uuid.Nil(), 10)
	if err != nil {
		t.Fatalf("ListMissingThumbnails() error = %v", err)
	}
	if len(all) != 3 {
		t.Fatalf("ListMissingThumbnails() len = %d, want 3", len(all))
	}
	for i, item := range all {
		if item.UserID != missingIDs[i] {
			t.Fatalf("ListMissingThumbnails()[%d] user = %s, want %s", i, item.UserID, missingIDs[i])
		}
		if item.PhotoKey != "users/"+item.UserID.String()+"/photo.jpg" {
			t.Fatalf("ListMissingThumbnails()[%d] photo key = %q", i, item.PhotoKey)
		}
	}

	firstPage, err := profileRepo.ListMissingThumbnails(ctx, uuid.Nil(), 2)
	if err != nil {
		t.Fatalf("ListMissingThumbnails(first page) error = %v", err)
	}
	if len(firstPage) != 2 || firstPage[0].UserID != missingIDs[0] || firstPage[1].UserID != missingIDs[1] {
		t.Fatalf("first page = %+v", firstPage)
	}

	secondPage, err := profileRepo.ListMissingThumbnails(ctx, firstPage[1].UserID, 2)
	if err != nil {
		t.Fatalf("ListMissingThumbnails(second page) error = %v", err)
	}
	if len(secondPage) != 1 || secondPage[0].UserID != missingIDs[2] {
		t.Fatalf("second page = %+v", secondPage)
	}

	target := missingIDs[1]
	matchingPhoto := "users/" + target.String() + "/photo.jpg"
	if updated, err := profileRepo.SetPhotoThumbKeyIfPhotoMatches(
		ctx,
		target,
		"users/"+target.String()+"/wrong.jpg",
		"thumb-wrong",
	); err != nil {
		t.Fatalf("SetPhotoThumbKeyIfPhotoMatches(wrong photo) error = %v", err)
	} else if updated {
		t.Fatal("SetPhotoThumbKeyIfPhotoMatches() updated on a non-matching photo")
	}

	if updated, err := profileRepo.SetPhotoThumbKeyIfPhotoMatches(
		ctx,
		target,
		matchingPhoto,
		"thumb-generated",
	); err != nil {
		t.Fatalf("SetPhotoThumbKeyIfPhotoMatches() error = %v", err)
	} else if !updated {
		t.Fatal("SetPhotoThumbKeyIfPhotoMatches() did not update the matching profile")
	}

	if updated, err := profileRepo.SetPhotoThumbKeyIfPhotoMatches(
		ctx,
		target,
		matchingPhoto,
		"thumb-again",
	); err != nil {
		t.Fatalf("SetPhotoThumbKeyIfPhotoMatches(repeat) error = %v", err)
	} else if updated {
		t.Fatal("SetPhotoThumbKeyIfPhotoMatches() overwrote an existing thumbnail")
	}

	remaining, err := profileRepo.ListMissingThumbnails(ctx, uuid.Nil(), 10)
	if err != nil {
		t.Fatalf("ListMissingThumbnails() after backfill error = %v", err)
	}
	if len(remaining) != 2 || remaining[0].UserID != missingIDs[0] || remaining[1].UserID != missingIDs[2] {
		t.Fatalf("remaining missing thumbnails = %+v", remaining)
	}
}

func TestOutboxRepositoryFetchAndMark(t *testing.T) {
	ctx := context.Background()
	truncateProfileTables(t)

	outboxRepository := outboxrepo.New(testPool)
	userID := uuid.NewV7()
	evt, err := event.NewProfileUpdated(userID, "alice", "Alice", "/media/avatar.jpg", 1)
	if err != nil {
		t.Fatalf("NewProfileUpdated() error = %v", err)
	}

	if err := outboxrepo.Enqueue(ctx, testPool, evt); err != nil {
		t.Fatalf("Enqueue() error = %v", err)
	}

	invalid := evt
	invalid.Key = ""
	if err := outboxrepo.Enqueue(ctx, testPool, invalid); err == nil {
		t.Fatal("Enqueue() with empty key succeeded, want error")
	}

	rolledBack, err := event.NewProfileUpdated(uuid.NewV7(), "bob", "Bob", "", 1)
	if err != nil {
		t.Fatalf("NewProfileUpdated() rollback event error = %v", err)
	}
	if err := profilerepo.WithinTx(ctx, testPool, func(ctx context.Context, tx pgx.Tx) error {
		if err := outboxrepo.Enqueue(ctx, tx, rolledBack); err != nil {
			return err
		}
		return errors.New("abort transaction")
	}); err == nil {
		t.Fatal("WithinTx() succeeded, want rollback error")
	}
	var rolledBackCount int
	if err := testPool.QueryRow(ctx, `
		SELECT count(*) FROM profile_outbox WHERE id = $1
	`, rolledBack.ID).Scan(&rolledBackCount); err != nil {
		t.Fatalf("count rolled back outbox row: %v", err)
	}
	if rolledBackCount != 0 {
		t.Fatalf("rolled back outbox rows = %d, want 0", rolledBackCount)
	}

	records, err := outboxRepository.FetchPending(ctx, 10)
	if err != nil {
		t.Fatalf("FetchPending() error = %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("FetchPending() len = %d, want 1", len(records))
	}
	record := records[0]
	if record.Event.ID != evt.ID || record.Event.Type != evt.Type || record.Event.Key != evt.Key {
		t.Fatalf("fetched event = %+v, want %+v", record.Event, evt)
	}
	if record.Attempts != 1 {
		t.Fatalf("attempts = %d, want 1", record.Attempts)
	}
	if string(record.Event.Payload) == "" {
		t.Fatal("fetched event payload is empty")
	}

	records, err = outboxRepository.FetchPending(ctx, 10)
	if err != nil {
		t.Fatalf("second FetchPending() error = %v", err)
	}
	if len(records) != 1 || records[0].Attempts != 2 {
		t.Fatalf("second FetchPending() = %+v, want one record with attempts 2", records)
	}

	if records, err := outboxRepository.FetchPending(ctx, 0); err != nil || len(records) != 0 {
		t.Fatalf("FetchPending(0) = %+v, error = %v", records, err)
	}

	if err := outboxRepository.MarkFailed(
		ctx,
		evt.ID,
		"broker unavailable",
		time.Now().Add(time.Minute),
	); err != nil {
		t.Fatalf("MarkFailed() error = %v", err)
	}

	records, err = outboxRepository.FetchPending(ctx, 10)
	if err != nil {
		t.Fatalf("FetchPending() after failure error = %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("FetchPending() after failure returned %d records, want 0", len(records))
	}

	var (
		lastError   string
		nextAttempt time.Time
	)
	if err := testPool.QueryRow(ctx, `
		SELECT last_error, next_attempt_at
		FROM profile_outbox
		WHERE id = $1
	`, evt.ID).Scan(&lastError, &nextAttempt); err != nil {
		t.Fatalf("query failed outbox row: %v", err)
	}
	if lastError != "broker unavailable" {
		t.Fatalf("last_error = %q, want %q", lastError, "broker unavailable")
	}
	if !nextAttempt.After(time.Now()) {
		t.Fatalf("next_attempt_at = %s, want in the future", nextAttempt)
	}

	if err := outboxRepository.MarkFailed(
		ctx,
		evt.ID,
		"broker unavailable",
		time.Now().Add(-time.Minute),
	); err != nil {
		t.Fatalf("MarkFailed(due) error = %v", err)
	}

	records, err = outboxRepository.FetchPending(ctx, 10)
	if err != nil {
		t.Fatalf("FetchPending() after retry due error = %v", err)
	}
	if len(records) != 1 || records[0].Attempts != 3 {
		t.Fatalf("FetchPending() after retry due = %+v, want one record with attempts 3", records)
	}

	if err := outboxRepository.MarkPublished(ctx, evt.ID); err != nil {
		t.Fatalf("MarkPublished() error = %v", err)
	}

	records, err = outboxRepository.FetchPending(ctx, 10)
	if err != nil {
		t.Fatalf("FetchPending() after publish error = %v", err)
	}
	if len(records) != 0 {
		t.Fatalf("FetchPending() after publish returned %d records, want 0", len(records))
	}

	var (
		published bool
		nullError bool
	)
	if err := testPool.QueryRow(ctx, `
		SELECT published_at IS NOT NULL, last_error IS NULL
		FROM profile_outbox
		WHERE id = $1
	`, evt.ID).Scan(&published, &nullError); err != nil {
		t.Fatalf("query published outbox row: %v", err)
	}
	if !published || !nullError {
		t.Fatalf("published = %v, last_error is null = %v, want true/true", published, nullError)
	}
}

func TestDispatcherPublishesOutboxEventToKafka(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	truncateProfileTables(t)

	profileRepo := newProfileRepo()
	userID := uuid.NewV7()
	login := uniqueLogin("kafka")
	createProfile(t, profileRepo, userID, login)

	updated, err := profileRepo.UpdateWithOutbox(ctx, userID, "Kafka Nick", nil, nil)
	if err != nil {
		t.Fatalf("UpdateWithOutbox() error = %v", err)
	}
	if updated.Revision != 1 {
		t.Fatalf("revision = %d, want 1", updated.Revision)
	}

	var evtID uuid.UUID
	if err := testPool.QueryRow(ctx, `
		SELECT id
		FROM profile_outbox
		WHERE message_key = $1
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`, event.ProfileUpdatedMessageKey(userID)).Scan(&evtID); err != nil {
		t.Fatalf("query outbox event ID: %v", err)
	}

	producer := eventbus.NewProducer(kafkaConfig(t))
	t.Cleanup(func() {
		if err := producer.Close(); err != nil {
			t.Logf("close producer: %v", err)
		}
	})

	dispatcher := outboxservice.New(
		outboxrepo.New(testPool),
		producer,
		outboxservice.Config{
			PollInterval: 20 * time.Millisecond,
			BatchSize:    10,
		},
	)

	runCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		dispatcher.Run(runCtx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     testBrokers,
		Topic:       event.TopicProfileEvents,
		Partition:   0,
		StartOffset: kafka.FirstOffset,
		MaxWait:     500 * time.Millisecond,
	})
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Logf("close kafka reader: %v", err)
		}
	})

	var message kafka.Message
	for {
		msg, err := reader.ReadMessage(ctx)
		if err != nil {
			t.Fatalf("read kafka message: %v", err)
		}

		var decoded event.Envelope
		if err := json.Unmarshal(msg.Value, &decoded); err != nil {
			continue
		}
		if decoded.ID == evtID {
			message = msg
			break
		}
	}

	if string(message.Key) != event.ProfileUpdatedMessageKey(userID) {
		t.Fatalf("kafka key = %q, want %q", message.Key, event.ProfileUpdatedMessageKey(userID))
	}

	var decoded event.Envelope
	if err := json.Unmarshal(message.Value, &decoded); err != nil {
		t.Fatalf("decode kafka message: %v", err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatalf("validate kafka event: %v", err)
	}
	if decoded.Type != event.TypeProfileUpdated {
		t.Fatalf("event type = %q, want %q", decoded.Type, event.TypeProfileUpdated)
	}

	var payload event.ProfileUpdatedPayload
	if err := decoded.PayloadAs(&payload); err != nil {
		t.Fatalf("decode event payload: %v", err)
	}
	if payload.UserID != userID ||
		payload.Login != login ||
		payload.Nickname != "Kafka Nick" ||
		payload.AvatarURL != "" ||
		payload.Revision != 1 {
		t.Fatalf("payload = %+v", payload)
	}

	waitFor(t, 10*time.Second, func() bool {
		var published bool
		err := testPool.QueryRow(ctx, `
			SELECT published_at IS NOT NULL FROM profile_outbox WHERE id = $1
		`, evtID).Scan(&published)
		return err == nil && published
	}, "outbox event was not marked as published")
}

func TestConsumerProcessesLoginUpdatesFromKafka(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	truncateProfileTables(t)

	profileRepo := newProfileRepo()
	profileService := profileservice.New(profileRepo, nil, nil, nil, 64, 500, 5<<20)
	consumer := eventbus.NewConsumer(kafkaConfig(t), profileService)

	runCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		consumer.Run(runCtx)
	}()
	t.Cleanup(func() {
		stop()
		<-done
	})

	writer := &kafka.Writer{
		Addr:         kafka.TCP(testBrokers...),
		Topic:        userEventsTopic,
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: 10 * time.Millisecond,
		WriteTimeout: 5 * time.Second,
		ReadTimeout:  5 * time.Second,
	}
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Logf("close kafka writer: %v", err)
		}
	})

	userID := uuid.NewV7()
	key := []byte("user_" + userID.String())
	messages := []kafka.Message{
		{Key: []byte("broken"), Value: []byte(`{"id":`)},
		{
			Key:   key,
			Value: mustJSON(t, loginUpdateEnvelope(userID, "first_login", 1)),
		},
		{
			Key:   key,
			Value: mustJSON(t, loginUpdateEnvelope(userID, "final_login", 2)),
		},
		{
			// An older version must not roll the synchronized login back.
			Key:   key,
			Value: mustJSON(t, loginUpdateEnvelope(userID, "stale_login", 1)),
		},
	}
	if err := writer.WriteMessages(ctx, messages...); err != nil {
		t.Fatalf("write kafka messages: %v", err)
	}

	waitFor(t, 20*time.Second, func() bool {
		profile, err := profileRepo.GetByID(ctx, userID)
		return err == nil &&
			profile.Login == "final_login" &&
			profile.SourceLoginVersion == 2 &&
			profile.Revision == 2
	}, "consumer did not apply the final login update")

	time.Sleep(500 * time.Millisecond)

	profile, err := profileRepo.GetByID(ctx, userID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if profile.Login != "final_login" ||
		profile.Nickname != "first_login" ||
		profile.SourceLoginVersion != 2 ||
		profile.Revision != 2 {
		t.Fatalf("profile after consumer processing = %+v", profile)
	}

	if count := outboxCount(t, event.ProfileUpdatedMessageKey(userID)); count != 2 {
		t.Fatalf("outbox rows after consumer processing = %d, want 2", count)
	}
}

func loginUpdateEnvelope(userID uuid.UUID, login string, loginVersion int64) map[string]any {
	return map[string]any{
		"id":             uuid.NewV7(),
		"type":           "LOGIN_UPDATE",
		"schema_version": 1,
		"occurred_at":    time.Now().UTC(),
		"payload": map[string]any{
			"user_id":       userID,
			"login":         login,
			"login_version": loginVersion,
		},
	}
}

func decodeProfileUpdated(t *testing.T, payload []byte) event.ProfileUpdatedPayload {
	t.Helper()

	var decoded event.ProfileUpdatedPayload
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("unmarshal profile updated payload: %v", err)
	}

	return decoded
}

func outboxCount(t *testing.T, messageKey string) int {
	t.Helper()

	var count int
	if err := testPool.QueryRow(context.Background(), `
		SELECT count(*) FROM profile_outbox WHERE message_key = $1
	`, messageKey).Scan(&count); err != nil {
		t.Fatalf("count outbox rows: %v", err)
	}

	return count
}

func compareUUID(a, b uuid.UUID) int {
	as, bs := a.String(), b.String()
	switch {
	case as < bs:
		return -1
	case as > bs:
		return 1
	default:
		return 0
	}
}
