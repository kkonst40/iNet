// Package post provides PostgreSQL-backed persistence for posts.
package post

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kkonst40/svc-feed/internal/domain/model"
	"github.com/kkonst40/svc-feed/internal/repository"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(
	ctx context.Context,
	post *model.Post,
	photos ...model.PostPhoto,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const query = `
		INSERT INTO posts (id, author_id, text, created_at)
		VALUES ($1, $2, $3, $4)
	`

	if _, err := tx.Exec(
		ctx,
		query,
		post.ID,
		post.AuthorID,
		post.Text,
		post.CreatedAt,
	); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	const photoQuery = `
		INSERT INTO post_photos (post_id, media_id, position)
		VALUES ($1, $2, $3)
	`
	for _, photo := range photos {
		if _, err := tx.Exec(ctx, photoQuery, post.ID, photo.MediaID, photo.Position); err != nil {
			return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) GetPhotos(
	ctx context.Context,
	postIDs []uuid.UUID,
) (map[uuid.UUID][]model.PostPhoto, error) {
	if len(postIDs) == 0 {
		return map[uuid.UUID][]model.PostPhoto{}, nil
	}

	const query = `
		SELECT post_id, media_id, position
		FROM post_photos
		WHERE post_id = ANY($1)
		ORDER BY post_id, position
	`

	rows, err := r.db.Query(ctx, query, postIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	result := make(map[uuid.UUID][]model.PostPhoto, len(postIDs))
	for rows.Next() {
		var (
			postID uuid.UUID
			photo  model.PostPhoto
		)
		if err := rows.Scan(&postID, &photo.MediaID, &photo.Position); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
		result[postID] = append(result[postID], photo)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return result, nil
}

func (r *Repository) Get(ctx context.Context, postID, viewerID uuid.UUID) (model.Post, error) {
	const query = `
		SELECT p.id, p.author_id, p.text, p.created_at, p.likes_count, p.comments_count,
		       EXISTS (
		           SELECT 1 FROM post_likes l
		           WHERE l.post_id = p.id AND l.user_id = $2
		       )
		FROM posts p
		WHERE p.id = $1
	`

	var post model.Post
	err := r.db.QueryRow(ctx, query, postID, viewerID).Scan(
		&post.ID,
		&post.AuthorID,
		&post.Text,
		&post.CreatedAt,
		&post.LikesCount,
		&post.CommentsCount,
		&post.LikedByMe,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Post{}, repository.ErrNotFound
	}
	if err != nil {
		return model.Post{}, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return post, nil
}

func (r *Repository) Delete(ctx context.Context, postID uuid.UUID) error {
	const query = `DELETE FROM posts WHERE id = $1`

	res, err := r.db.Exec(ctx, query, postID)
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	if res.RowsAffected() == 0 {
		return repository.ErrNotFound
	}

	return nil
}

func (r *Repository) GetFeed(
	ctx context.Context,
	viewerID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]model.Post, error) {
	const queryStart = `
		SELECT p.id, p.author_id, p.text, p.created_at, p.likes_count, p.comments_count,
		       EXISTS (
		           SELECT 1 FROM post_likes l
		           WHERE l.post_id = p.id AND l.user_id = $1
		       )
		FROM posts p
		WHERE p.author_id = $1
		   OR p.author_id IN (
		       SELECT s.followee_id FROM subscriptions s WHERE s.follower_id = $1
		   )
		ORDER BY p.id DESC
		LIMIT $2
	`

	const query = `
		SELECT p.id, p.author_id, p.text, p.created_at, p.likes_count, p.comments_count,
		       EXISTS (
		           SELECT 1 FROM post_likes l
		           WHERE l.post_id = p.id AND l.user_id = $1
		       )
		FROM posts p
		WHERE (
		          p.author_id = $1
		          OR p.author_id IN (
		              SELECT s.followee_id FROM subscriptions s WHERE s.follower_id = $1
		          )
		      )
		  AND p.id < $2
		ORDER BY p.id DESC
		LIMIT $3
	`

	var (
		rows pgx.Rows
		err  error
	)
	if from == uuid.Nil() {
		rows, err = r.db.Query(ctx, queryStart, viewerID, count)
	} else {
		rows, err = r.db.Query(ctx, query, viewerID, from, count)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	return scanPosts(rows)
}

func (r *Repository) GetByAuthor(
	ctx context.Context,
	authorID uuid.UUID,
	viewerID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]model.Post, error) {
	const queryStart = `
		SELECT p.id, p.author_id, p.text, p.created_at, p.likes_count, p.comments_count,
		       EXISTS (
		           SELECT 1 FROM post_likes l
		           WHERE l.post_id = p.id AND l.user_id = $2
		       )
		FROM posts p
		WHERE p.author_id = $1
		ORDER BY p.id DESC
		LIMIT $3
	`

	const query = `
		SELECT p.id, p.author_id, p.text, p.created_at, p.likes_count, p.comments_count,
		       EXISTS (
		           SELECT 1 FROM post_likes l
		           WHERE l.post_id = p.id AND l.user_id = $2
		       )
		FROM posts p
		WHERE p.author_id = $1 AND p.id < $3
		ORDER BY p.id DESC
		LIMIT $4
	`

	var (
		rows pgx.Rows
		err  error
	)
	if from == uuid.Nil() {
		rows, err = r.db.Query(ctx, queryStart, authorID, viewerID, count)
	} else {
		rows, err = r.db.Query(ctx, query, authorID, viewerID, from, count)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	return scanPosts(rows)
}

func (r *Repository) CountByAuthor(ctx context.Context, authorID uuid.UUID) (int, error) {
	const query = `SELECT count(*) FROM posts WHERE author_id = $1`

	var count int
	if err := r.db.QueryRow(ctx, query, authorID).Scan(&count); err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return count, nil
}

func scanPosts(rows pgx.Rows) ([]model.Post, error) {
	var posts []model.Post

	for rows.Next() {
		var post model.Post
		if err := rows.Scan(
			&post.ID,
			&post.AuthorID,
			&post.Text,
			&post.CreatedAt,
			&post.LikesCount,
			&post.CommentsCount,
			&post.LikedByMe,
		); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}

		posts = append(posts, post)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return posts, nil
}
