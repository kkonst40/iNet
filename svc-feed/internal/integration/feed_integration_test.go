//go:build integration

package integration_test

import (
	"context"
	"database/sql"
	"log"
	"os"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/kkonst40/svc-feed/internal/domain/model"
	commentrepo "github.com/kkonst40/svc-feed/internal/repository/comment"
	likerepo "github.com/kkonst40/svc-feed/internal/repository/like"
	postrepo "github.com/kkonst40/svc-feed/internal/repository/post"
	subscriptionrepo "github.com/kkonst40/svc-feed/internal/repository/subscription"
	"github.com/kkonst40/svc-feed/migrations"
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
		postgres.WithDatabase("feed_test"),
		postgres.WithUsername("feed_test"),
		postgres.WithPassword("feed_test"),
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
		log.Fatalf("apply feed migrations: %v", err)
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

func resetDB(t *testing.T) {
	t.Helper()

	if _, err := testPool.Exec(
		context.Background(),
		`TRUNCATE TABLE comments, post_likes, post_photos, posts, subscriptions`,
	); err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
}

func TestFeedIncludesOwnAndFollowedPosts(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	postRepository := postrepo.New(testPool)
	subscriptionRepository := subscriptionrepo.New(testPool)

	viewer := uuid.NewV7()
	alice := uuid.NewV7()
	bob := uuid.NewV7()
	stranger := uuid.NewV7()

	for _, authorID := range []uuid.UUID{alice, bob} {
		subscription := modelSubscription(uuid.NewV7(), viewer, authorID)
		if err := subscriptionRepository.Follow(ctx, &subscription); err != nil {
			t.Fatalf("follow %v: %v", authorID, err)
		}
	}

	created := make([]uuid.UUID, 0, 4)
	for _, authorID := range []uuid.UUID{alice, bob, viewer, stranger} {
		post := postModel(uuid.NewV7(), authorID, "text")
		if err := postRepository.Create(ctx, &post); err != nil {
			t.Fatalf("create post: %v", err)
		}
		created = append(created, post.ID)
	}
	expected := []uuid.UUID{created[0], created[1], created[2]}
	slices.SortFunc(expected, func(a, b uuid.UUID) int {
		return b.Compare(a)
	})

	posts, err := postRepository.GetFeed(ctx, viewer, uuid.Nil(), 20)
	if err != nil {
		t.Fatalf("get feed: %v", err)
	}

	if len(posts) != len(expected) {
		t.Fatalf("feed length = %d, want %d", len(posts), len(expected))
	}
	for i, post := range posts {
		if post.ID != expected[i] {
			t.Fatalf("feed[%d] = %v, want %v", i, post.ID, expected[i])
		}
	}

	alicePosts, err := postRepository.GetByAuthor(ctx, alice, viewer, uuid.Nil(), 20)
	if err != nil {
		t.Fatalf("get alice posts: %v", err)
	}
	if len(alicePosts) != 1 || alicePosts[0].ID != created[0] {
		t.Fatalf("alice posts = %+v, want one post %v", alicePosts, created[0])
	}

	aliceCount, err := postRepository.CountByAuthor(ctx, alice)
	if err != nil {
		t.Fatalf("count alice posts: %v", err)
	}
	if aliceCount != 1 {
		t.Fatalf("alice posts count = %d, want 1", aliceCount)
	}

	aliceFollowers, err := subscriptionRepository.CountFollowers(ctx, alice)
	if err != nil {
		t.Fatalf("count alice followers: %v", err)
	}
	if aliceFollowers != 1 {
		t.Fatalf("alice followers = %d, want 1", aliceFollowers)
	}

	viewerFollowing, err := subscriptionRepository.CountFollowing(ctx, viewer)
	if err != nil {
		t.Fatalf("count viewer following: %v", err)
	}
	if viewerFollowing != 2 {
		t.Fatalf("viewer following = %d, want 2", viewerFollowing)
	}

	following, err := subscriptionRepository.Exists(ctx, viewer, alice)
	if err != nil {
		t.Fatalf("check subscription: %v", err)
	}
	if !following {
		t.Fatal("viewer must follow alice")
	}
}

func TestLikesAreIdempotentAndUpdateCounter(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	postRepository := postrepo.New(testPool)
	likeRepository := likerepo.New(testPool)

	post := postModel(uuid.NewV7(), uuid.NewV7(), "liked post")
	if err := postRepository.Create(ctx, &post); err != nil {
		t.Fatalf("create post: %v", err)
	}

	userID := uuid.NewV7()

	count, err := likeRepository.Add(ctx, post.ID, userID)
	if err != nil {
		t.Fatalf("add like: %v", err)
	}
	if count != 1 {
		t.Fatalf("likes count after add = %d, want 1", count)
	}

	count, err = likeRepository.Add(ctx, post.ID, userID)
	if err != nil {
		t.Fatalf("add duplicate like: %v", err)
	}
	if count != 1 {
		t.Fatalf("likes count after duplicate = %d, want 1", count)
	}

	stored, err := postRepository.Get(ctx, post.ID, userID)
	if err != nil {
		t.Fatalf("get post: %v", err)
	}
	if stored.LikesCount != 1 || !stored.LikedByMe {
		t.Fatalf("stored post = %+v, want likes_count=1 liked_by_me=true", stored)
	}

	count, err = likeRepository.Remove(ctx, post.ID, userID)
	if err != nil {
		t.Fatalf("remove like: %v", err)
	}
	if count != 0 {
		t.Fatalf("likes count after remove = %d, want 0", count)
	}

	count, err = likeRepository.Remove(ctx, post.ID, userID)
	if err != nil {
		t.Fatalf("remove duplicate like: %v", err)
	}
	if count != 0 {
		t.Fatalf("likes count after duplicate remove = %d, want 0", count)
	}
}

func TestCommentTreeAndCascadeCounter(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	postRepository := postrepo.New(testPool)
	commentRepository := commentrepo.New(testPool)

	post := postModel(uuid.NewV7(), uuid.NewV7(), "commented post")
	if err := postRepository.Create(ctx, &post); err != nil {
		t.Fatalf("create post: %v", err)
	}

	root := commentModel(uuid.NewV7(), post.ID, uuid.NewV7(), nil, "root")
	if err := commentRepository.Create(ctx, &root); err != nil {
		t.Fatalf("create root comment: %v", err)
	}

	reply := commentModel(uuid.NewV7(), post.ID, uuid.NewV7(), &root.ID, "reply")
	if err := commentRepository.Create(ctx, &reply); err != nil {
		t.Fatalf("create reply: %v", err)
	}

	rootReply := commentModel(uuid.NewV7(), post.ID, uuid.NewV7(), &reply.ID, "reply to reply")
	if err := commentRepository.Create(ctx, &rootReply); err != nil {
		t.Fatalf("create nested reply: %v", err)
	}

	stored, err := postRepository.Get(ctx, post.ID, uuid.NewV7())
	if err != nil {
		t.Fatalf("get post: %v", err)
	}
	if stored.CommentsCount != 3 {
		t.Fatalf("comments_count = %d, want 3", stored.CommentsCount)
	}

	flat, err := commentRepository.GetTree(ctx, post.ID, uuid.Nil(), 20)
	if err != nil {
		t.Fatalf("get comment tree: %v", err)
	}
	if len(flat) != 3 {
		t.Fatalf("comment tree length = %d, want 3", len(flat))
	}

	deleted, err := commentRepository.DeleteSubtree(ctx, root.ID, post.ID)
	if err != nil {
		t.Fatalf("delete comment subtree: %v", err)
	}
	if deleted != 3 {
		t.Fatalf("deleted comments = %d, want 3", deleted)
	}

	stored, err = postRepository.Get(ctx, post.ID, uuid.NewV7())
	if err != nil {
		t.Fatalf("get post after delete: %v", err)
	}
	if stored.CommentsCount != 0 {
		t.Fatalf("comments_count after delete = %d, want 0", stored.CommentsCount)
	}

	flat, err = commentRepository.GetTree(ctx, post.ID, uuid.Nil(), 20)
	if err != nil {
		t.Fatalf("get comment tree after delete: %v", err)
	}
	if len(flat) != 0 {
		t.Fatalf("comment tree length after delete = %d, want 0", len(flat))
	}
}

func TestCommentTreeCursor(t *testing.T) {
	resetDB(t)
	ctx := context.Background()

	postRepository := postrepo.New(testPool)
	commentRepository := commentrepo.New(testPool)

	post := postModel(uuid.NewV7(), uuid.NewV7(), "post")
	if err := postRepository.Create(ctx, &post); err != nil {
		t.Fatalf("create post: %v", err)
	}

	roots := make([]uuid.UUID, 0, 3)
	for range 3 {
		root := commentModel(uuid.NewV7(), post.ID, uuid.NewV7(), nil, "root")
		if err := commentRepository.Create(ctx, &root); err != nil {
			t.Fatalf("create root comment: %v", err)
		}
		roots = append(roots, root.ID)
	}
	slices.SortFunc(roots, func(a, b uuid.UUID) int {
		return b.Compare(a)
	})

	first, err := commentRepository.GetTree(ctx, post.ID, uuid.Nil(), 2)
	if err != nil {
		t.Fatalf("get first page: %v", err)
	}
	if len(first) != 2 {
		t.Fatalf("first page length = %d, want 2", len(first))
	}

	second, err := commentRepository.GetTree(ctx, post.ID, roots[1], 2)
	if err != nil {
		t.Fatalf("get second page: %v", err)
	}
	if len(second) != 1 {
		t.Fatalf("second page length = %d, want 1", len(second))
	}
	if second[0].ID != roots[2] {
		t.Fatalf("second page comment = %v, want %v", second[0].ID, roots[2])
	}
}

func modelSubscription(id, followerID, followeeID uuid.UUID) model.Subscription {
	return model.Subscription{
		ID:         id,
		FollowerID: followerID,
		FolloweeID: followeeID,
		CreatedAt:  time.Now(),
	}
}

func postModel(id, authorID uuid.UUID, text string) model.Post {
	return model.Post{
		ID:        id,
		AuthorID:  authorID,
		Text:      text,
		CreatedAt: time.Now(),
	}
}

func commentModel(id, postID, authorID uuid.UUID, parentID *uuid.UUID, text string) model.Comment {
	return model.Comment{
		ID:              id,
		PostID:          postID,
		AuthorID:        authorID,
		ParentCommentID: parentID,
		Text:            text,
		CreatedAt:       time.Now(),
	}
}
