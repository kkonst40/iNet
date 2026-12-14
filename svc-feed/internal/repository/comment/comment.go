// Package comment provides PostgreSQL-backed persistence for comments.
package comment

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

func (r *Repository) Create(ctx context.Context, comment *model.Comment) error {
	const insertQuery = `
		INSERT INTO comments (id, post_id, author_id, parent_comment_id, text, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	const counterQuery = `
		UPDATE posts
		SET comments_count = comments_count + 1
		WHERE id = $1
	`

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	// Locking the post row first serializes comment creation with subtree
	// deletion (which also locks the post) and keeps comments_count exact.
	res, err := tx.Exec(ctx, counterQuery, comment.PostID)
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	if res.RowsAffected() == 0 {
		return repository.ErrNotFound
	}

	if _, err := tx.Exec(
		ctx,
		insertQuery,
		comment.ID,
		comment.PostID,
		comment.AuthorID,
		comment.ParentCommentID,
		comment.Text,
		comment.CreatedAt,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return repository.ErrNotFound
		}

		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) Get(ctx context.Context, commentID uuid.UUID) (model.Comment, error) {
	const query = `
		SELECT id, post_id, author_id, parent_comment_id, text, created_at
		FROM comments
		WHERE id = $1
	`

	var comment model.Comment
	err := r.db.QueryRow(ctx, query, commentID).Scan(
		&comment.ID,
		&comment.PostID,
		&comment.AuthorID,
		&comment.ParentCommentID,
		&comment.Text,
		&comment.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Comment{}, repository.ErrNotFound
	}
	if err != nil {
		return model.Comment{}, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return comment, nil
}

// DeleteSubtree deletes a comment together with all its descendants and
// decrements the post comments counter by the number of removed comments.
func (r *Repository) DeleteSubtree(ctx context.Context, commentID, postID uuid.UUID) (int64, error) {
	const lockQuery = `SELECT id FROM posts WHERE id = $1 FOR UPDATE`
	const countQuery = `
		WITH RECURSIVE subtree AS (
		    SELECT id FROM comments WHERE id = $1 AND post_id = $2
		    UNION ALL
		    SELECT c.id
		    FROM comments c
		    JOIN subtree s ON c.parent_comment_id = s.id
		    WHERE c.post_id = $2
		)
		SELECT count(*) FROM subtree
	`
	const deleteQuery = `DELETE FROM comments WHERE id = $1 AND post_id = $2`
	const counterQuery = `
		UPDATE posts
		SET comments_count = comments_count - $1
		WHERE id = $2
	`

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var lockedPostID uuid.UUID
	if err := tx.QueryRow(ctx, lockQuery, postID).Scan(&lockedPostID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, repository.ErrNotFound
		}
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	var deletedCount int64
	if err := tx.QueryRow(ctx, countQuery, commentID, postID).Scan(&deletedCount); err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	if deletedCount == 0 {
		return 0, repository.ErrNotFound
	}

	res, err := tx.Exec(ctx, deleteQuery, commentID, postID)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	if res.RowsAffected() == 0 {
		return 0, repository.ErrNotFound
	}

	if _, err := tx.Exec(ctx, counterQuery, deletedCount, postID); err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return deletedCount, nil
}

// GetTree returns a page of root comments and all their descendants. The
// result is flat and ordered by id ascending; the service assembles the tree.
func (r *Repository) GetTree(
	ctx context.Context,
	postID uuid.UUID,
	from uuid.UUID,
	count int,
) ([]model.Comment, error) {
	const queryStart = `
		WITH RECURSIVE roots AS (
		    SELECT id
		    FROM comments
		    WHERE post_id = $1 AND parent_comment_id IS NULL
		    ORDER BY id DESC
		    LIMIT $2
		),
		tree AS (
		    SELECT c.id, c.post_id, c.author_id, c.parent_comment_id, c.text, c.created_at
		    FROM comments c
		    JOIN roots r ON r.id = c.id
		    UNION ALL
		    SELECT c.id, c.post_id, c.author_id, c.parent_comment_id, c.text, c.created_at
		    FROM comments c
		    JOIN tree t ON c.parent_comment_id = t.id AND c.post_id = t.post_id
		)
		SELECT id, post_id, author_id, parent_comment_id, text, created_at
		FROM tree
		ORDER BY id
	`

	const query = `
		WITH RECURSIVE roots AS (
		    SELECT id
		    FROM comments
		    WHERE post_id = $1
		      AND parent_comment_id IS NULL
		      AND id < $2
		    ORDER BY id DESC
		    LIMIT $3
		),
		tree AS (
		    SELECT c.id, c.post_id, c.author_id, c.parent_comment_id, c.text, c.created_at
		    FROM comments c
		    JOIN roots r ON r.id = c.id
		    UNION ALL
		    SELECT c.id, c.post_id, c.author_id, c.parent_comment_id, c.text, c.created_at
		    FROM comments c
		    JOIN tree t ON c.parent_comment_id = t.id AND c.post_id = t.post_id
		)
		SELECT id, post_id, author_id, parent_comment_id, text, created_at
		FROM tree
		ORDER BY id
	`

	var (
		rows pgx.Rows
		err  error
	)
	if from == uuid.Nil() {
		rows, err = r.db.Query(ctx, queryStart, postID, count)
	} else {
		rows, err = r.db.Query(ctx, query, postID, from, count)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	var comments []model.Comment
	for rows.Next() {
		var comment model.Comment
		if err := rows.Scan(
			&comment.ID,
			&comment.PostID,
			&comment.AuthorID,
			&comment.ParentCommentID,
			&comment.Text,
			&comment.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}

		comments = append(comments, comment)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return comments, nil
}
