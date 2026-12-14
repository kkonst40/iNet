// Package chat provides PostgreSQL-backed persistence for chats.
package chat

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"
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

func (r *Repository) GetChat(ctx context.Context, chatID uuid.UUID) (model.Chat, error) {
	const query = `
		SELECT id, name, is_group, last_message_at
		FROM chats
		WHERE id = $1
	`

	var chat model.Chat
	err := r.db.QueryRow(ctx, query, chatID).Scan(
		&chat.ID,
		&chat.Name,
		&chat.IsGroup,
		&chat.LastMessageAt,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return model.Chat{}, repository.ErrNotFound
	}
	if err != nil {
		return model.Chat{}, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return chat, nil
}

func (r *Repository) GetUserChats(ctx context.Context, userID uuid.UUID, filter model.ChatFilter) ([]model.Chat, error) {
	const queryAll = `
		SELECT c.id, c.name, c.is_group, c.last_message_at
		FROM chatusers u
		LEFT JOIN chats c
		ON u.chat_id = c.id
		WHERE u.user_id = $1
		ORDER BY c.last_message_at DESC
	`

	const queryOneOf = `
		SELECT c.id, c.name, c.is_group, c.last_message_at
		FROM chatusers u
		LEFT JOIN chats c
		ON u.chat_id = c.id
		WHERE u.user_id = $1 AND c.is_group = $2
		ORDER BY c.last_message_at DESC
	`

	var rows pgx.Rows
	var err error

	switch filter {
	case model.AllChats:
		rows, err = r.db.Query(ctx, queryAll, userID)
	case model.GroupChats:
		rows, err = r.db.Query(ctx, queryOneOf, userID, true)
	case model.PersonalChats:
		rows, err = r.db.Query(ctx, queryOneOf, userID, false)
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	var chats []model.Chat

	for rows.Next() {
		var chat model.Chat
		if err := rows.Scan(
			&chat.ID,
			&chat.Name,
			&chat.IsGroup,
			&chat.LastMessageAt,
		); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}

		chats = append(chats, chat)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return chats, nil
}

func (r *Repository) CreateGroupChat(ctx context.Context, chat *model.Chat, creatorID uuid.UUID, userIDs []uuid.UUID) error {
	const chatQuery = `
		INSERT INTO chats (id, name, is_group, last_message_at)
		VALUES ($1, $2, $3, $4)
	`
	const creatorQuery = `
		INSERT INTO chatusers (user_id, chat_id, role)
		VALUES ($1, $2, $3)
	`
	const usersQuery = `
		INSERT INTO chatusers (user_id, chat_id, role)
		SELECT u_id, $1, $2
		FROM UNNEST($3::uuid[]) AS u_id
		ON CONFLICT (user_id, chat_id) DO NOTHING
		RETURNING user_id
	`

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err = tx.Exec(
		ctx,
		chatQuery,
		chat.ID,
		chat.Name,
		chat.IsGroup,
		chat.LastMessageAt,
	); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if _, err = tx.Exec(
		ctx,
		creatorQuery,
		creatorID,
		chat.ID,
		model.Owner,
	); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if len(userIDs) > 0 {
		if _, err = tx.Exec(ctx, usersQuery, chat.ID, model.Common, userIDs); err != nil {
			return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) CreatePersonalChat(ctx context.Context, chat *model.Chat, userID1, userID2 uuid.UUID) error {
	const chatQuery = `
		INSERT INTO chats (id, name, is_group, last_message_at)
		VALUES ($1, $2, $3, $4)
	`
	const userQuery = `
		INSERT INTO chatusers (user_id, chat_id, role)
		VALUES ($1, $2, $3), ($4, $5, $6)
	`

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err = tx.Exec(
		ctx,
		chatQuery,
		chat.ID,
		chat.Name,
		chat.IsGroup,
		chat.LastMessageAt,
	); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if _, err = tx.Exec(
		ctx,
		userQuery,
		userID1,
		chat.ID,
		model.Owner,
		userID2,
		chat.ID,
		model.Owner,
	); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) UpdateChatName(ctx context.Context, chatID uuid.UUID, name string) error {
	const query = `
		UPDATE chats
		SET name = $1
		WHERE id = $2
	`

	res, err := r.db.Exec(ctx, query, name, chatID)
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if res.RowsAffected() == 0 {
		return repository.ErrNotFound
	}

	return nil
}

func (r *Repository) GetChatMediaLinks(
	ctx context.Context,
	chatID uuid.UUID,
) ([]model.ChatMediaLink, error) {
	const query = `
		SELECT m.id, ma.media_id
		FROM messages m
		JOIN message_attachments ma ON ma.message_id = m.id
		WHERE m.chat_id = $1
	`

	rows, err := r.db.Query(ctx, query, chatID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	links := make([]model.ChatMediaLink, 0)
	for rows.Next() {
		var link model.ChatMediaLink
		if err := rows.Scan(&link.MessageID, &link.MediaID); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return links, nil
}

func (r *Repository) DeleteChat(ctx context.Context, chatID uuid.UUID) error {
	const query = `
		DELETE FROM chats
		WHERE id = $1
	`

	if _, err := r.db.Exec(ctx, query, chatID); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) DeletePersonalChat(ctx context.Context, userID1, userID2 uuid.UUID) error {
	const query = `
		DELETE FROM chats
		WHERE id = (
		    SELECT chat_id
		    FROM chatusers
		    WHERE chat_id IN (
		        SELECT id FROM chats WHERE is_group = false
		    )
		    AND user_id IN ($1, $2)
		    GROUP BY chat_id
		    HAVING COUNT(DISTINCT user_id) = 2
		);
	`

	if _, err := r.db.Exec(ctx, query, userID1, userID2); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) ChatExists(ctx context.Context, chatID uuid.UUID) (bool, error) {
	const query = `
		SELECT EXISTS(
			SELECT 1
			FROM chats
			WHERE id = $1
		)
	`

	var exists bool

	err := r.db.QueryRow(ctx, query, chatID).Scan(
		&exists,
	)

	if err != nil {
		return false, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return exists, nil
}
