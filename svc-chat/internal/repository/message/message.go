// Package message provides PostgreSQL-backed persistence for messages.
package message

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

func (r *Repository) GetMessage(ctx context.Context, msgID uuid.UUID) (model.Message, error) {
	const query = `
		SELECT id, user_id, chat_id, text, created_at, reply_to_message_id,
		       forwarded_from_user_id
		FROM messages
		WHERE id = $1
	`

	var (
		msg                 model.Message
		forwardedFromUserID *uuid.UUID
	)
	err := r.db.QueryRow(ctx, query, msgID).Scan(
		&msg.ID,
		&msg.UserID,
		&msg.ChatID,
		&msg.Text,
		&msg.CreatedAt,
		&msg.ReplyToMessageID,
		&forwardedFromUserID,
	)

	if errors.Is(err, pgx.ErrNoRows) {
		return model.Message{}, repository.ErrNotFound
	}
	if err != nil {
		return model.Message{}, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if forwardedFromUserID != nil {
		msg.ForwardedFrom = &model.ForwardedFrom{UserID: *forwardedFromUserID}
	}

	return msg, nil
}

func (r *Repository) GetChatMessages(ctx context.Context, chatID uuid.UUID, from uuid.UUID, count int64) ([]model.Message, error) {
	const queryStart = `
        SELECT m.id, m.user_id, m.chat_id, m.text, m.created_at,
               m.reply_to_message_id, r.user_id, r.text,
               m.forwarded_from_user_id
		FROM messages m
		LEFT JOIN messages r ON r.id = m.reply_to_message_id
        WHERE m.chat_id = $1
        ORDER BY m.id DESC
        LIMIT $2
	`

	const query = `
		SELECT m.id, m.user_id, m.chat_id, m.text, m.created_at,
		       m.reply_to_message_id, r.user_id, r.text,
		       m.forwarded_from_user_id
		FROM messages m
		LEFT JOIN messages r ON r.id = m.reply_to_message_id
		WHERE m.chat_id = $1
			AND m.id < $2
		ORDER BY m.id DESC
		LIMIT $3;
	`

	var rows pgx.Rows
	var err error
	if from == uuid.Nil() {
		rows, err = r.db.Query(ctx, queryStart, chatID, count)
	} else {
		rows, err = r.db.Query(ctx, query, chatID, from, count)
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	var messages []model.Message

	for rows.Next() {
		var (
			msg                 model.Message
			replyUserID         *uuid.UUID
			replyText           *string
			forwardedFromUserID *uuid.UUID
		)

		if err := rows.Scan(
			&msg.ID,
			&msg.UserID,
			&msg.ChatID,
			&msg.Text,
			&msg.CreatedAt,
			&msg.ReplyToMessageID,
			&replyUserID,
			&replyText,
			&forwardedFromUserID,
		); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}

		if msg.ReplyToMessageID != nil && replyUserID != nil && replyText != nil {
			msg.ReplyTo = &model.MessagePreview{
				ID:     *msg.ReplyToMessageID,
				UserID: *replyUserID,
				Text:   *replyText,
			}
		}

		if forwardedFromUserID != nil {
			msg.ForwardedFrom = &model.ForwardedFrom{UserID: *forwardedFromUserID}
		}

		messages = append(messages, msg)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return messages, nil
}

func (r *Repository) GetAttachments(
	ctx context.Context,
	messageIDs []uuid.UUID,
) (map[uuid.UUID][]model.Attachment, error) {
	if len(messageIDs) == 0 {
		return map[uuid.UUID][]model.Attachment{}, nil
	}

	const query = `
		SELECT message_id, media_id, position
		FROM message_attachments
		WHERE message_id = ANY($1)
		ORDER BY message_id, position
	`

	rows, err := r.db.Query(ctx, query, messageIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	result := make(map[uuid.UUID][]model.Attachment, len(messageIDs))
	for rows.Next() {
		var (
			messageID uuid.UUID
			mediaID   uuid.UUID
			position  int
		)
		if err := rows.Scan(&messageID, &mediaID, &position); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
		result[messageID] = append(result[messageID], model.Attachment{ID: mediaID})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return result, nil
}

func (r *Repository) UserHasMediaAccess(
	ctx context.Context,
	mediaID uuid.UUID,
	userID uuid.UUID,
) (bool, error) {
	const query = `
		SELECT EXISTS (
			SELECT 1
			FROM message_attachments ma
			JOIN messages m ON m.id = ma.message_id
			JOIN chatusers cu ON cu.chat_id = m.chat_id
			WHERE ma.media_id = $1 AND cu.user_id = $2
		)
	`

	var exists bool
	if err := r.db.QueryRow(ctx, query, mediaID, userID).Scan(&exists); err != nil {
		return false, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return exists, nil
}

func (r *Repository) CreateMessage(ctx context.Context, msg *model.Message) error {
	const msgQuery = `
		INSERT INTO messages (
			id, user_id, chat_id, text, created_at, reply_to_message_id,
			forwarded_from_user_id
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`

	const chatQuery = `
		UPDATE chats
		SET last_message_at = $1
		WHERE id = $2
	`

	var forwardedFromUserID *uuid.UUID
	if msg.ForwardedFrom != nil {
		forwardedFromUserID = &msg.ForwardedFrom.UserID
	}

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err = tx.Exec(
		ctx,
		msgQuery,
		msg.ID,
		msg.UserID,
		msg.ChatID,
		msg.Text,
		msg.CreatedAt,
		msg.ReplyToMessageID,
		forwardedFromUserID,
	); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			if pgErr.Code == "23503" {
				switch pgErr.ConstraintName {
				case "fk_messages_chat", "fk_messages_user", "fk_messages_reply":
					return repository.ErrNotFound
				}
			}
		}

		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	const attachmentQuery = `
		INSERT INTO message_attachments (message_id, media_id, position)
		VALUES ($1, $2, $3)
	`
	for position, attachment := range msg.Attachments {
		if _, err := tx.Exec(ctx, attachmentQuery, msg.ID, attachment.ID, position); err != nil {
			return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
	}

	res, err := tx.Exec(ctx, chatQuery, msg.CreatedAt, msg.ChatID)
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if res.RowsAffected() == 0 {
		return repository.ErrNotFound
	}

	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) UpdateMessage(ctx context.Context, msg *model.Message) error {
	const query = `
		UPDATE messages
		SET text = $1
		WHERE id = $2
	`

	res, err := r.db.Exec(ctx, query, msg.Text, msg.ID)
	if err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if res.RowsAffected() == 0 {
		return repository.ErrNotFound
	}

	return nil
}

func (r *Repository) DeleteMessage(ctx context.Context, msgID uuid.UUID) error {
	const query = `
		DELETE FROM messages
		WHERE id = $1
	`

	if _, err := r.db.Exec(ctx, query, msgID); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}
