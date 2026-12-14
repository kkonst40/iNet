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
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	goredis "github.com/redis/go-redis/v9"
	"github.com/segmentio/kafka-go"
	tckafka "github.com/testcontainers/testcontainers-go/modules/kafka"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/kkonst40/svc-chat/internal/config"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	chatrepo "github.com/kkonst40/svc-chat/internal/repository/chat"
	chatuserrepo "github.com/kkonst40/svc-chat/internal/repository/chatuser"
	"github.com/kkonst40/svc-chat/internal/service/cache"
	"github.com/kkonst40/svc-chat/internal/service/eventbus"
	"github.com/kkonst40/svc-chat/migrations"
)

var (
	testPool       *pgxpool.Pool
	testBrokers    []string
	testRedisAddr  string
	kafkaContainer *tckafka.KafkaContainer
	pgContainer    *postgres.PostgresContainer
	redisContainer *tcredis.RedisContainer
)

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var err error
	pgContainer, err = postgres.Run(
		ctx,
		"postgres:17-alpine",
		postgres.WithDatabase("chat_test"),
		postgres.WithUsername("chat_test"),
		postgres.WithPassword("chat_test"),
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
		log.Fatalf("apply chat migrations: %v", err)
	}

	testPool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		log.Fatalf("create postgres pool: %v", err)
	}

	redisContainer, err = tcredis.Run(ctx, "redis:8-alpine")
	if err != nil {
		log.Fatalf("start redis container: %v", err)
	}
	testRedisAddr, err = redisContainer.Endpoint(ctx, "")
	if err != nil {
		log.Fatalf("get redis endpoint: %v", err)
	}

	kafkaContainer, err = tckafka.Run(
		ctx,
		"confluentinc/confluent-local:7.5.0",
		tckafka.WithClusterID("chat-integration"),
	)
	if err != nil {
		log.Fatalf("start kafka container: %v", err)
	}

	testBrokers, err = kafkaContainer.Brokers(ctx)
	if err != nil {
		log.Fatalf("get kafka brokers: %v", err)
	}
	if err := createTopic(ctx, testBrokers[0], "profile-events"); err != nil {
		log.Fatalf("create kafka topic: %v", err)
	}

	code := m.Run()

	testPool.Close()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer shutdownCancel()
	if err := kafkaContainer.Terminate(shutdownCtx); err != nil {
		log.Printf("terminate kafka container: %v", err)
	}
	if err := redisContainer.Terminate(shutdownCtx); err != nil {
		log.Printf("terminate redis container: %v", err)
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

func truncateChatTables(t *testing.T) {
	t.Helper()

	if _, err := testPool.Exec(context.Background(), "TRUNCATE messages, chatusers, chats CASCADE"); err != nil {
		t.Fatalf("truncate chat tables: %v", err)
	}
}

func TestPostgresRepositories(t *testing.T) {
	ctx := context.Background()
	truncateChatTables(t)

	chatRepo := chatrepo.New(testPool)
	chatUserRepo := chatuserrepo.New(testPool)

	chat := &model.Chat{
		ID:            uuid.New(),
		Name:          "integration chat",
		IsGroup:       true,
		LastMessageAt: time.Now().UTC(),
	}
	creatorID := uuid.New()
	memberID := uuid.New()

	if err := chatRepo.CreateGroupChat(ctx, chat, creatorID, []uuid.UUID{memberID}); err != nil {
		t.Fatalf("CreateGroupChat() error = %v", err)
	}

	storedChat, err := chatRepo.GetChat(ctx, chat.ID)
	if err != nil {
		t.Fatalf("GetChat() error = %v", err)
	}
	if storedChat.ID != chat.ID || storedChat.Name != chat.Name || !storedChat.IsGroup {
		t.Fatalf("stored chat = %+v", storedChat)
	}

	inChat, err := chatUserRepo.UserInChat(ctx, chat.ID, memberID)
	if err != nil {
		t.Fatalf("UserInChat() error = %v", err)
	}
	if !inChat {
		t.Fatal("member is not in chat")
	}

	inChat, err = chatUserRepo.UserInChat(ctx, chat.ID, uuid.New())
	if err != nil {
		t.Fatalf("UserInChat() error = %v", err)
	}
	if inChat {
		t.Fatal("unknown user is unexpectedly in chat")
	}
}

func TestConsumerProcessesKafkaEventsAndUpdatesRedis(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	redisClient := goredis.NewClient(&goredis.Options{Addr: testRedisAddr})
	t.Cleanup(func() {
		if err := redisClient.Close(); err != nil {
			t.Logf("close redis client: %v", err)
		}
	})
	if err := redisClient.FlushDB(ctx).Err(); err != nil {
		t.Fatalf("flush redis: %v", err)
	}

	userInfoCache := cache.NewRedisUserInfoCache(redisClient, time.Hour)
	userID := uuid.New()
	consumer := eventbus.NewConsumer(kafkaConfig(t), userInfoCache)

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
		Topic:        "profile-events",
		Balancer:     &kafka.Hash{},
		RequiredAcks: kafka.RequireAll,
		BatchTimeout: 10 * time.Millisecond,
	}
	t.Cleanup(func() {
		if err := writer.Close(); err != nil {
			t.Logf("close kafka writer: %v", err)
		}
	})

	messages := []kafka.Message{
		{Key: []byte("broken"), Value: []byte(`{"id":`)},
		{
			Key: []byte("user_" + userID.String()),
			Value: mustJSON(t, eventEnvelope(
				eventTypeProfileUpdated,
				profileUpdatedPayload(userID, "first_login", "First Nick", "/media/first.png", 1),
			)),
		},
		{
			Key: []byte("user_" + userID.String()),
			Value: mustJSON(t, eventEnvelope(
				eventTypeProfileUpdated,
				profileUpdatedPayload(userID, "final_login", "Final Nick", "/media/final.png", 2),
			)),
		},
		{
			// An older revision must not roll the cache back.
			Key: []byte("user_" + userID.String()),
			Value: mustJSON(t, eventEnvelope(
				eventTypeProfileUpdated,
				profileUpdatedPayload(userID, "stale_login", "Stale Nick", "/media/stale.png", 1),
			)),
		},
	}

	if err := writer.WriteMessages(ctx, messages...); err != nil {
		t.Fatalf("write kafka messages: %v", err)
	}

	key := "user_info:" + userID.String()
	waitFor(t, 20*time.Second, func() bool {
		infos, err := userInfoCache.GetUserInfos(ctx, []uuid.UUID{userID})
		return err == nil && infos[userID].Login == "final_login" && infos[userID].Revision == 2
	}, "consumer did not update redis with the final profile")

	time.Sleep(500 * time.Millisecond)
	infos, err := userInfoCache.GetUserInfos(ctx, []uuid.UUID{userID})
	if err != nil {
		t.Fatalf("get user info: %v", err)
	}
	if infos[userID].Login != "final_login" ||
		infos[userID].Nickname != "Final Nick" ||
		infos[userID].AvatarURL != "/media/final.png" {
		t.Fatalf("cache rolled back: %+v", infos[userID])
	}

	ttl, err := redisClient.TTL(ctx, key).Result()
	if err != nil {
		t.Fatalf("redis TTL: %v", err)
	}
	if ttl <= 0 {
		t.Fatalf("redis TTL = %s, want positive", ttl)
	}

	keys, err := redisClient.Keys(ctx, "user_info:*").Result()
	if err != nil {
		t.Fatalf("redis keys: %v", err)
	}
	if len(keys) != 1 || keys[0] != key {
		t.Fatalf("cache keys = %v, want only %q", keys, key)
	}
}

const eventTypeProfileUpdated = "PROFILE_UPDATED"

func eventEnvelope(eventType string, payload any) map[string]any {
	return map[string]any{
		"id":             uuid.New(),
		"type":           eventType,
		"schema_version": 1,
		"occurred_at":    time.Now().UTC(),
		"payload":        payload,
	}
}

func profileUpdatedPayload(
	userID uuid.UUID,
	login string,
	nickname string,
	avatarURL string,
	revision int64,
) map[string]any {
	return map[string]any{
		"user_id":    userID,
		"login":      login,
		"nickname":   nickname,
		"avatar_url": avatarURL,
		"revision":   revision,
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()

	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	return data
}
