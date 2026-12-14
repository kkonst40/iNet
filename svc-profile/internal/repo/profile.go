package repo

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	errs "github.com/kkonst40/svc-profile/internal/domain/errors"
	"github.com/kkonst40/svc-profile/internal/domain/event"
	"github.com/kkonst40/svc-profile/internal/domain/model"
	"github.com/kkonst40/svc-profile/internal/repo/outbox"
)

type Repo struct {
	db        *pgxpool.Pool
	publicURL func(key string) string
}

func New(db *pgxpool.Pool, publicURL func(key string) string) *Repo {
	if publicURL == nil {
		publicURL = func(string) string { return "" }
	}

	return &Repo{db: db, publicURL: publicURL}
}

const profileColumns = `
	user_id, login, nickname, bio, birth_date, photo_key, photo_thumb_key,
	revision, source_login_version, created_at, updated_at
`

func (r *Repo) GetByID(ctx context.Context, userID uuid.UUID) (model.Profile, error) {
	const query = `
		SELECT ` + profileColumns + `
		FROM profiles
		WHERE user_id = $1
	`

	profile, err := scanProfile(r.db.QueryRow(ctx, query, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Profile{}, errs.ErrProfileNotFound
	}
	if err != nil {
		return model.Profile{}, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}

	return profile, nil
}

func (r *Repo) GetByLogin(ctx context.Context, login string) (model.Profile, error) {
	const query = `
		SELECT ` + profileColumns + `
		FROM profiles
		WHERE login = $1
		ORDER BY updated_at DESC
		LIMIT 1
	`

	profile, err := scanProfile(r.db.QueryRow(ctx, query, login))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Profile{}, errs.ErrProfileNotFound
	}
	if err != nil {
		return model.Profile{}, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}

	return profile, nil
}

// GetByIDs returns profiles keyed by user ID. Missing users are absent from
// the result.
func (r *Repo) GetByIDs(
	ctx context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]model.Profile, error) {
	result := make(map[uuid.UUID]model.Profile, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}

	const query = `
		SELECT ` + profileColumns + `
		FROM profiles
		WHERE user_id = ANY($1)
	`

	rows, err := r.db.Query(ctx, query, userIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}
	defer rows.Close()

	for rows.Next() {
		profile, err := scanProfile(rows)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
		}
		result[profile.UserID] = profile
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}

	return result, nil
}

// GetByLogins returns profiles keyed by login. If the denormalized login copy
// contains duplicates, the most recently updated profile wins.
func (r *Repo) GetByLogins(
	ctx context.Context,
	logins []string,
) (map[string]model.Profile, error) {
	result := make(map[string]model.Profile, len(logins))
	if len(logins) == 0 {
		return result, nil
	}

	const query = `
		SELECT ` + profileColumns + `
		FROM profiles
		WHERE login = ANY($1)
		ORDER BY updated_at DESC
	`

	rows, err := r.db.Query(ctx, query, logins)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}
	defer rows.Close()

	for rows.Next() {
		profile, err := scanProfile(rows)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
		}
		if _, exists := result[profile.Login]; !exists {
			result[profile.Login] = profile
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}

	return result, nil
}

// GetAvatarKeysByIDs returns only users that currently have a generated
// avatar. Missing users and users without a photo are simply absent from the
// map.
func (r *Repo) GetAvatarKeysByIDs(
	ctx context.Context,
	userIDs []uuid.UUID,
) (map[uuid.UUID]string, error) {
	result := make(map[uuid.UUID]string, len(userIDs))
	if len(userIDs) == 0 {
		return result, nil
	}

	const query = `
		SELECT user_id, photo_thumb_key
		FROM profiles
		WHERE user_id = ANY($1)
		  AND photo_thumb_key IS NOT NULL
	`

	rows, err := r.db.Query(ctx, query, userIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}
	defer rows.Close()

	for rows.Next() {
		var (
			userID   uuid.UUID
			photoKey pgtype.Text
		)
		if err := rows.Scan(&userID, &photoKey); err != nil {
			return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
		}
		if photoKey.Valid {
			result[userID] = photoKey.String
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}

	return result, nil
}

// CreateIfNotExists inserts a profile unless one already exists for the user.
// It is safe to call concurrently and is used for lazy profile creation.
func (r *Repo) CreateIfNotExists(ctx context.Context, profile *model.Profile) (model.Profile, error) {
	const query = `
		INSERT INTO profiles (
			user_id, login, nickname, bio, birth_date, photo_key,
			revision, source_login_version
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (user_id) DO NOTHING
		RETURNING ` + profileColumns + `
	`

	created, err := scanProfile(r.db.QueryRow(
		ctx,
		query,
		profile.UserID,
		profile.Login,
		profile.Nickname,
		nullableString(profile.Bio),
		nullableDate(profile.BirthDate),
		nullableString(profile.PhotoKey),
		profile.Revision,
		profile.SourceLoginVersion,
	))
	if err == nil {
		return created, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return model.Profile{}, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}

	existing, err := r.GetByID(ctx, profile.UserID)
	if err != nil {
		return model.Profile{}, fmt.Errorf("load profile after conflict: %w", err)
	}

	return existing, nil
}

// UpdateWithOutbox updates editable profile fields and atomically enqueues
// PROFILE_UPDATED when the nickname changes.
func (r *Repo) UpdateWithOutbox(
	ctx context.Context,
	userID uuid.UUID,
	nickname string,
	bio *string,
	birthDate *time.Time,
) (model.Profile, error) {
	var updated model.Profile

	err := WithinTx(ctx, r.db, func(ctx context.Context, tx pgx.Tx) error {
		var currentNickname string
		err := tx.QueryRow(ctx, `
			SELECT nickname
			FROM profiles
			WHERE user_id = $1
			FOR UPDATE
		`, userID).Scan(&currentNickname)
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.ErrProfileNotFound
		}
		if err != nil {
			return fmt.Errorf("%w: %w", errs.ErrDatabase, err)
		}

		nicknameChanged := currentNickname != nickname

		query := `
			UPDATE profiles
			SET nickname = $2,
			    bio = $3,
			    birth_date = $4,
			    updated_at = now()
			WHERE user_id = $1
			RETURNING ` + profileColumns + `
		`
		if nicknameChanged {
			query = `
				UPDATE profiles
				SET nickname = $2,
				    bio = $3,
				    birth_date = $4,
				    revision = revision + 1,
				    updated_at = now()
				WHERE user_id = $1
				RETURNING ` + profileColumns + `
			`
		}

		updated, err = scanProfile(tx.QueryRow(
			ctx,
			query,
			userID,
			nickname,
			nullableString(bio),
			nullableDate(birthDate),
		))
		if err != nil {
			return fmt.Errorf("%w: %w", errs.ErrDatabase, err)
		}

		if !nicknameChanged {
			return nil
		}

		return r.enqueueProfileUpdated(ctx, tx, updated)
	})
	if err != nil {
		return model.Profile{}, err
	}

	return updated, nil
}

// ApplyLoginUpdateWithOutbox applies a LOGIN_UPDATE using login_version to
// reject stale or duplicate events. It creates a missing profile and emits
// PROFILE_UPDATED when the stored login actually changes.
func (r *Repo) ApplyLoginUpdateWithOutbox(
	ctx context.Context,
	userID uuid.UUID,
	login string,
	loginVersion int64,
) error {
	return WithinTx(ctx, r.db, func(ctx context.Context, tx pgx.Tx) error {
		var (
			currentLogin   string
			currentVersion int64
		)

		err := tx.QueryRow(ctx, `
			SELECT login, source_login_version
			FROM profiles
			WHERE user_id = $1
			FOR UPDATE
		`, userID).Scan(
			&currentLogin,
			&currentVersion,
		)

		if errors.Is(err, pgx.ErrNoRows) {
			const insert = `
				INSERT INTO profiles (
					user_id, login, nickname, revision, source_login_version
				)
				VALUES ($1, $2, $2, 1, $3)
				RETURNING ` + profileColumns + `
			`

			profile, insertErr := scanProfile(tx.QueryRow(
				ctx,
				insert,
				userID,
				login,
				loginVersion,
			))
			if insertErr != nil {
				return fmt.Errorf("%w: %w", errs.ErrDatabase, insertErr)
			}

			return r.enqueueProfileUpdated(ctx, tx, profile)
		}
		if err != nil {
			return fmt.Errorf("%w: %w", errs.ErrDatabase, err)
		}

		if loginVersion == 0 && currentVersion > 0 {
			// Legacy event without a version must not overwrite a newer state.
			return nil
		}
		if loginVersion > 0 && loginVersion <= currentVersion {
			return nil
		}

		if currentLogin == login {
			// The login itself did not change, but remember the newer source
			// version so older events are rejected later.
			if loginVersion > currentVersion {
				if _, err := tx.Exec(ctx, `
					UPDATE profiles
					SET source_login_version = $2,
					    updated_at = now()
					WHERE user_id = $1
				`, userID, loginVersion); err != nil {
					return fmt.Errorf("%w: %w", errs.ErrDatabase, err)
				}
			}

			return nil
		}

		const update = `
			UPDATE profiles
			SET login = $2,
			    source_login_version = $3,
			    revision = revision + 1,
			    updated_at = now()
			WHERE user_id = $1
			RETURNING ` + profileColumns + `
		`

		profile, err := scanProfile(tx.QueryRow(
			ctx,
			update,
			userID,
			login,
			loginVersion,
		))
		if err != nil {
			return fmt.Errorf("%w: %w", errs.ErrDatabase, err)
		}

		return r.enqueueProfileUpdated(ctx, tx, profile)
	})
}

func (r *Repo) enqueueProfileUpdated(ctx context.Context, tx pgx.Tx, profile model.Profile) error {
	avatarURL := ""
	if profile.PhotoThumbKey != nil {
		avatarURL = r.publicURL(*profile.PhotoThumbKey)
	}

	evt, err := event.NewProfileUpdated(
		profile.UserID,
		profile.Login,
		profile.Nickname,
		avatarURL,
		profile.Revision,
	)
	if err != nil {
		return fmt.Errorf("create profile updated event: %w", err)
	}

	return outbox.Enqueue(ctx, tx, evt)
}

// SetPhotoKeys replaces the profile photo keys, increments the profile
// revision and atomically enqueues PROFILE_UPDATED with the new avatar URL.
func (r *Repo) SetPhotoKeys(
	ctx context.Context,
	userID uuid.UUID,
	photoKey *string,
	photoThumbKey *string,
) (model.Profile, error) {
	var updated model.Profile

	err := WithinTx(ctx, r.db, func(ctx context.Context, tx pgx.Tx) error {
		const query = `
			UPDATE profiles
			SET photo_key = $2,
			    photo_thumb_key = $3,
			    revision = revision + 1,
			    updated_at = now()
			WHERE user_id = $1
			RETURNING ` + profileColumns + `
		`

		var err error
		updated, err = scanProfile(tx.QueryRow(
			ctx,
			query,
			userID,
			nullableString(photoKey),
			nullableString(photoThumbKey),
		))
		if errors.Is(err, pgx.ErrNoRows) {
			return errs.ErrProfileNotFound
		}
		if err != nil {
			return fmt.Errorf("%w: %w", errs.ErrDatabase, err)
		}

		return r.enqueueProfileUpdated(ctx, tx, updated)
	})
	if err != nil {
		return model.Profile{}, err
	}

	return updated, nil
}

// ListMissingThumbnails returns a page of profiles that have an original
// photo but no generated avatar yet. Pagination is keyset-based by user_id.
func (r *Repo) ListMissingThumbnails(
	ctx context.Context,
	afterUserID uuid.UUID,
	limit int,
) ([]model.PhotoBackfillItem, error) {
	if limit <= 0 {
		limit = 100
	}

	const query = `
		SELECT user_id, photo_key
		FROM profiles
		WHERE photo_key IS NOT NULL
		  AND photo_thumb_key IS NULL
		  AND user_id > $1
		ORDER BY user_id
		LIMIT $2
	`

	rows, err := r.db.Query(ctx, query, afterUserID, limit)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}
	defer rows.Close()

	items := make([]model.PhotoBackfillItem, 0, limit)
	for rows.Next() {
		var (
			item     model.PhotoBackfillItem
			photoKey pgtype.Text
		)
		if err := rows.Scan(&item.UserID, &photoKey); err != nil {
			return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
		}
		if photoKey.Valid {
			item.PhotoKey = photoKey.String
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}

	return items, nil
}

// SetPhotoThumbKeyIfPhotoMatches stores a generated avatar only if the
// original photo is still the one that was used for generation. This keeps
// backfill safe when a user replaces their photo concurrently.
func (r *Repo) SetPhotoThumbKeyIfPhotoMatches(
	ctx context.Context,
	userID uuid.UUID,
	photoKey string,
	photoThumbKey string,
) (bool, error) {
	const query = `
		UPDATE profiles
		SET photo_thumb_key = $3,
		    updated_at = now()
		WHERE user_id = $1
		  AND photo_key = $2
		  AND photo_thumb_key IS NULL
	`

	res, err := r.db.Exec(ctx, query, userID, photoKey, photoThumbKey)
	if err != nil {
		return false, fmt.Errorf("%w: %w", errs.ErrDatabase, err)
	}

	return res.RowsAffected() > 0, nil
}

func scanProfile(row pgx.Row) (model.Profile, error) {
	var (
		profile       model.Profile
		bio           pgtype.Text
		birthDate     pgtype.Date
		photoKey      pgtype.Text
		photoThumbKey pgtype.Text
	)

	err := row.Scan(
		&profile.UserID,
		&profile.Login,
		&profile.Nickname,
		&bio,
		&birthDate,
		&photoKey,
		&photoThumbKey,
		&profile.Revision,
		&profile.SourceLoginVersion,
		&profile.CreatedAt,
		&profile.UpdatedAt,
	)
	if err != nil {
		return model.Profile{}, err
	}

	if bio.Valid {
		value := bio.String
		profile.Bio = &value
	}
	if birthDate.Valid {
		value := birthDate.Time
		profile.BirthDate = &value
	}
	if photoKey.Valid {
		value := photoKey.String
		profile.PhotoKey = &value
	}
	if photoThumbKey.Valid {
		value := photoThumbKey.String
		profile.PhotoThumbKey = &value
	}

	return profile, nil
}

func nullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableDate(value *time.Time) any {
	if value == nil {
		return nil
	}
	return pgtype.Date{Time: *value, Valid: true}
}
