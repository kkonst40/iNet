// Package like provides PostgreSQL-backed persistence for post likes.
package like

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kkonst40/svc-feed/internal/repository"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

// Add creates a like if it does not exist and increments the post counter.
// The post row is locked first, so likes and comment counters on the same post
// are serialized and cannot drift under concurrent writes.
func (r *Repository) Add(ctx context.Context, postID, userID uuid.UUID) (int, error) {
	const lockQuery = `SELECT likes_count FROM posts WHERE id = $1 FOR UPDATE`
	const insertQuery = `
		INSERT INTO post_likes (post_id, user_id)
		VALUES ($1, $2)
		ON CONFLICT (post_id, user_id) DO NOTHING
	`
	const counterQuery = `UPDATE posts SET likes_count = $1 WHERE id = $2`

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var count int
	if err := tx.QueryRow(ctx, lockQuery, postID).Scan(&count); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, repository.ErrNotFound
		}
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	res, err := tx.Exec(ctx, insertQuery, postID, userID)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	if res.RowsAffected() > 0 {
		count++
		if _, err := tx.Exec(ctx, counterQuery, count, postID); err != nil {
			return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return count, nil
}

// Remove deletes a like if it exists and decrements the post counter. It is
// idempotent and returns the resulting likes count.
func (r *Repository) Remove(ctx context.Context, postID, userID uuid.UUID) (int, error) {
	const lockQuery = `SELECT likes_count FROM posts WHERE id = $1 FOR UPDATE`
	const deleteQuery = `DELETE FROM post_likes WHERE post_id = $1 AND user_id = $2`
	const counterQuery = `UPDATE posts SET likes_count = $1 WHERE id = $2`

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var count int
	if err := tx.QueryRow(ctx, lockQuery, postID).Scan(&count); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, repository.ErrNotFound
		}
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	res, err := tx.Exec(ctx, deleteQuery, postID, userID)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	if res.RowsAffected() > 0 {
		count--
		if count < 0 {
			return 0, fmt.Errorf("%w: likes_count would become negative", repository.ErrDatabase)
		}
		if _, err := tx.Exec(ctx, counterQuery, count, postID); err != nil {
			return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return count, nil
}
