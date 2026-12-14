// Package subscription provides PostgreSQL-backed persistence for follows.
package subscription

import (
	"context"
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

func (r *Repository) Follow(ctx context.Context, subscription *model.Subscription) error {
	const query = `
		INSERT INTO subscriptions (id, follower_id, followee_id, created_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (follower_id, followee_id) DO NOTHING
	`

	if _, err := r.db.Exec(
		ctx,
		query,
		subscription.ID,
		subscription.FollowerID,
		subscription.FolloweeID,
		subscription.CreatedAt,
	); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) Unfollow(ctx context.Context, followerID, followeeID uuid.UUID) error {
	const query = `DELETE FROM subscriptions WHERE follower_id = $1 AND followee_id = $2`

	if _, err := r.db.Exec(ctx, query, followerID, followeeID); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) Exists(ctx context.Context, followerID, followeeID uuid.UUID) (bool, error) {
	const query = `
		SELECT EXISTS(
		    SELECT 1 FROM subscriptions
		    WHERE follower_id = $1 AND followee_id = $2
		)
	`

	var exists bool
	if err := r.db.QueryRow(ctx, query, followerID, followeeID).Scan(&exists); err != nil {
		return false, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return exists, nil
}

func (r *Repository) CountFollowers(ctx context.Context, userID uuid.UUID) (int, error) {
	const query = `SELECT count(*) FROM subscriptions WHERE followee_id = $1`

	var count int
	if err := r.db.QueryRow(ctx, query, userID).Scan(&count); err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return count, nil
}

func (r *Repository) CountFollowing(ctx context.Context, userID uuid.UUID) (int, error) {
	const query = `SELECT count(*) FROM subscriptions WHERE follower_id = $1`

	var count int
	if err := r.db.QueryRow(ctx, query, userID).Scan(&count); err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return count, nil
}

func (r *Repository) ListFollowers(
	ctx context.Context,
	userID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]model.Subscription, error) {
	const queryStart = `
		SELECT id, follower_id, followee_id, created_at
		FROM subscriptions
		WHERE followee_id = $1
		ORDER BY id DESC
		LIMIT $2
	`
	const query = `
		SELECT id, follower_id, followee_id, created_at
		FROM subscriptions
		WHERE followee_id = $1 AND id < $2
		ORDER BY id DESC
		LIMIT $3
	`

	return r.list(ctx, queryStart, query, userID, from, count)
}

func (r *Repository) ListFollowing(
	ctx context.Context,
	userID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]model.Subscription, error) {
	const queryStart = `
		SELECT id, follower_id, followee_id, created_at
		FROM subscriptions
		WHERE follower_id = $1
		ORDER BY id DESC
		LIMIT $2
	`
	const query = `
		SELECT id, follower_id, followee_id, created_at
		FROM subscriptions
		WHERE follower_id = $1 AND id < $2
		ORDER BY id DESC
		LIMIT $3
	`

	return r.list(ctx, queryStart, query, userID, from, count)
}

func (r *Repository) list(
	ctx context.Context,
	queryStart string,
	query string,
	userID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]model.Subscription, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if from == uuid.Nil() {
		rows, err = r.db.Query(ctx, queryStart, userID, count)
	} else {
		rows, err = r.db.Query(ctx, query, userID, from, count)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	var subscriptions []model.Subscription
	for rows.Next() {
		var subscription model.Subscription
		if err := rows.Scan(
			&subscription.ID,
			&subscription.FollowerID,
			&subscription.FolloweeID,
			&subscription.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}

		subscriptions = append(subscriptions, subscription)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return subscriptions, nil
}
