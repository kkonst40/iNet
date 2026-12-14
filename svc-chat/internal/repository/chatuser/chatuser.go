// Package user provides PostgreSQL-backed persistence for chat participants.
package chatuser

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kkonst40/svc-chat/internal/domain/model"
	"github.com/kkonst40/svc-chat/internal/repository"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository {
	return &Repository{
		db: db,
	}
}

func (r *Repository) GetChatUser(ctx context.Context, chatID, userID uuid.UUID) (model.ChatUser, error) {
	const query = `
		SELECT user_id, chat_id, role
		FROM chatusers
		WHERE user_id = $1 AND chat_id = $2
	`

	var user model.ChatUser
	err := r.db.QueryRow(ctx, query, userID, chatID).Scan(
		&user.ID,
		&user.ChatID,
		&user.Role,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return model.ChatUser{}, repository.ErrNotFound
	}
	if err != nil {
		return model.ChatUser{}, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return user, nil
}

func (r *Repository) GetChatUserIDs(ctx context.Context, chatID uuid.UUID) ([]uuid.UUID, error) {
	const query = `
		SELECT user_id
		FROM chatusers
		WHERE chat_id = $1
	`

	rows, err := r.db.Query(ctx, query, chatID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	var userIDs []uuid.UUID
	for rows.Next() {
		var userID uuid.UUID
		if err := rows.Scan(&userID); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}

		userIDs = append(userIDs, userID)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return userIDs, nil
}

func (r *Repository) GetChatUsers(ctx context.Context, chatID uuid.UUID) ([]model.ChatUser, error) {
	const query = `
		SELECT user_id, chat_id, role
		FROM chatusers
		WHERE chat_id = $1
	`

	rows, err := r.db.Query(ctx, query, chatID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	var users []model.ChatUser
	for rows.Next() {
		var user model.ChatUser
		if err := rows.Scan(
			&user.ID,
			&user.ChatID,
			&user.Role,
		); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}

		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return users, nil
}

func (r *Repository) GetPersonalChatsInterlocutors(ctx context.Context, userID uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	const query = `
		SELECT c.id, u2.user_id
		FROM chatusers u1
		JOIN chats c ON u1.chat_id = c.id
		JOIN chatusers u2 ON u1.chat_id = u2.chat_id
		WHERE u1.user_id = $1
			AND c.is_group = FALSE
			AND u2.user_id != $1;
	`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	chatsInterlocutors := make(map[uuid.UUID]uuid.UUID)
	for rows.Next() {
		var chatID uuid.UUID
		var interlocutorID uuid.UUID
		if err := rows.Scan(&chatID, &interlocutorID); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}

		chatsInterlocutors[chatID] = interlocutorID
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return chatsInterlocutors, nil

}

func (r *Repository) AddChatUsers(ctx context.Context, chatID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(userIDs) == 0 {
		return make([]uuid.UUID, 0), nil
	}

	const query = `
		INSERT INTO chatusers (user_id, chat_id, role)
		SELECT u_id, $1, $2
		FROM UNNEST($3::uuid[]) AS u_id
		ON CONFLICT (user_id, chat_id) DO NOTHING
		RETURNING user_id
	`

	rows, err := r.db.Query(ctx, query, chatID, model.Common, userIDs)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23503" && pgErr.ConstraintName == "fk_chatusers_chat" {
				return nil, repository.ErrNotFound
			}
		}
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	insertedIDs := make([]uuid.UUID, 0, len(userIDs))
	for rows.Next() {
		var returnedID uuid.UUID
		if err := rows.Scan(&returnedID); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
		insertedIDs = append(insertedIDs, returnedID)
	}

	return insertedIDs, nil
}

func (r *Repository) DeleteChatUser(ctx context.Context, chatID uuid.UUID, userID uuid.UUID) error {
	const (
		chatQuery = `
			SELECT is_group
			FROM chats
			WHERE id = $1
			FOR UPDATE
		`
		userQuery = `
			SELECT role
			FROM chatusers
			WHERE user_id = $1 AND chat_id = $2
		`
		ownersQuery = `
			SELECT COUNT(*)
			FROM chatusers
			WHERE chat_id = $1 AND role = $2
		`
		deleteQuery = `
			DELETE FROM chatusers
			WHERE user_id = $1 AND chat_id = $2
		`
	)

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	var isGroup bool
	err = tx.QueryRow(ctx, chatQuery, chatID).Scan(&isGroup)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	var role model.Role
	err = tx.QueryRow(ctx, userQuery, userID, chatID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return repository.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	// Locking the chat row above serializes concurrent leaves, so the group
	// cannot lose its last owner even if several owners leave at the same time.
	if isGroup && role == model.Owner {
		var owners int
		if err := tx.QueryRow(ctx, ownersQuery, chatID, model.Owner).Scan(&owners); err != nil {
			return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
		if owners <= 1 {
			return repository.ErrLastOwner
		}
	}

	res, err := tx.Exec(ctx, deleteQuery, userID, chatID)
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if res.RowsAffected() == 0 {
		return repository.ErrNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) UpdateChatUserRole(ctx context.Context, chatID, userID uuid.UUID, newRole model.Role) error {
	const query = `
		UPDATE chatusers
		SET role = $1
		WHERE user_id = $2 AND chat_id = $3
	`

	res, err := r.db.Exec(ctx, query, newRole, userID, chatID)
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if res.RowsAffected() == 0 {
		return repository.ErrNotFound
	}

	return nil
}

func (r *Repository) UserInChat(ctx context.Context, chatID, userID uuid.UUID) (bool, error) {
	const query = `
		SELECT EXISTS(
			SELECT 1
			FROM chatusers
			WHERE user_id = $1 AND chat_id = $2
		)
	`

	var exists bool

	err := r.db.QueryRow(ctx, query, userID, chatID).Scan(
		&exists,
	)

	if err != nil {
		return false, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return exists, nil
}
