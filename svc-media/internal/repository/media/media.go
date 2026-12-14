// Package media provides PostgreSQL-backed persistence for media assets.
package media

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/kkonst40/svc-media/internal/domain/model"
	"github.com/kkonst40/svc-media/internal/repository"
)

const assetColumns = `
	id, owner_id, purpose, visibility, kind, file_name, bucket, object_key, thumb_key,
	content_type, size_bytes, thumb_content_type, thumb_size_bytes,
	width, height, status, created_at, expires_at
`

const assetColumnsAliased = `
	a.id, a.owner_id, a.purpose, a.visibility, a.kind, a.file_name, a.bucket, a.object_key, a.thumb_key,
	a.content_type, a.size_bytes, a.thumb_content_type, a.thumb_size_bytes,
	a.width, a.height, a.status, a.created_at, a.expires_at
`

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Create(ctx context.Context, asset *model.Asset) error {
	const query = `
		INSERT INTO media_assets (
			id, owner_id, purpose, visibility, kind, file_name, bucket, object_key, thumb_key,
			content_type, size_bytes, thumb_content_type, thumb_size_bytes,
			width, height, status, created_at, expires_at
		)
		VALUES (
			$1, $2, $3, $4, $5, $6, $7, $8, $9,
			$10, $11, $12, $13, $14, $15, $16, $17, $18
		)
	`

	if _, err := r.db.Exec(
		ctx,
		query,
		asset.ID,
		asset.OwnerID,
		asset.Purpose,
		asset.Visibility,
		asset.Kind,
		asset.FileName,
		asset.Bucket,
		asset.ObjectKey,
		asset.ThumbKey,
		asset.ContentType,
		asset.SizeBytes,
		asset.ThumbContentType,
		asset.ThumbSizeBytes,
		asset.Width,
		asset.Height,
		asset.Status,
		asset.CreatedAt,
		asset.ExpiresAt,
	); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

func (r *Repository) Get(ctx context.Context, mediaID uuid.UUID) (model.Asset, error) {
	const query = `SELECT ` + assetColumns + ` FROM media_assets WHERE id = $1`

	asset, err := scanAsset(r.db.QueryRow(ctx, query, mediaID))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Asset{}, repository.ErrNotFound
	}
	if err != nil {
		return model.Asset{}, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return asset, nil
}

func (r *Repository) GetMany(
	ctx context.Context,
	mediaIDs []uuid.UUID,
) ([]model.Asset, error) {
	if len(mediaIDs) == 0 {
		return []model.Asset{}, nil
	}

	const query = `SELECT ` + assetColumns + ` FROM media_assets WHERE id = ANY($1)`

	rows, err := r.db.Query(ctx, query, mediaIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	assets := make([]model.Asset, 0, len(mediaIDs))
	for rows.Next() {
		asset, scanErr := scanAsset(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, scanErr)
		}
		assets = append(assets, asset)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return assets, nil
}

// Attach links media assets to a resource. For posts, an asset may belong to
// only one resource. For chat messages, reusing an asset is allowed because a
// forwarded message references the same media.
func (r *Repository) Attach(
	ctx context.Context,
	mediaIDs []uuid.UUID,
	ownerID uuid.UUID,
	expectedPurpose model.Purpose,
	resourceType string,
	resourceID uuid.UUID,
	allowExisting bool,
) ([]model.Asset, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const selectQuery = `SELECT ` + assetColumns + ` FROM media_assets WHERE id = ANY($1) FOR UPDATE`

	rows, err := tx.Query(ctx, selectQuery, mediaIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	assets := make([]model.Asset, 0, len(mediaIDs))
	for rows.Next() {
		asset, scanErr := scanAsset(rows)
		if scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, scanErr)
		}
		assets = append(assets, asset)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if len(assets) != len(mediaIDs) {
		return nil, repository.ErrNotFound
	}

	existingLinks := make(map[uuid.UUID]model.Link, len(assets))
	const linksQuery = `
		SELECT media_id, resource_type, resource_id
		FROM media_links
		WHERE media_id = ANY($1)
	`
	linkRows, err := tx.Query(ctx, linksQuery, mediaIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	for linkRows.Next() {
		var link model.Link
		if scanErr := linkRows.Scan(&link.MediaID, &link.ResourceType, &link.ResourceID); scanErr != nil {
			linkRows.Close()
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, scanErr)
		}
		existingLinks[link.MediaID] = link
	}
	linkRows.Close()
	if err := linkRows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	now := time.Now()
	for _, asset := range assets {
		if asset.OwnerID != ownerID {
			return nil, repository.ErrForbidden
		}
		if asset.Purpose != expectedPurpose {
			return nil, repository.ErrConflict
		}
		if asset.Status == model.StatusDeleting {
			return nil, repository.ErrConflict
		}
		if asset.Status == model.StatusPending &&
			asset.ExpiresAt != nil &&
			asset.ExpiresAt.Before(now) {
			return nil, repository.ErrConflict
		}

		if link, ok := existingLinks[asset.ID]; ok {
			sameResource := link.ResourceType == resourceType && link.ResourceID == resourceID
			if !sameResource && !allowExisting {
				return nil, repository.ErrConflict
			}
		}
	}

	const insertLink = `
		INSERT INTO media_links (media_id, resource_type, resource_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (media_id, resource_type, resource_id) DO NOTHING
	`
	for _, asset := range assets {
		if _, err := tx.Exec(ctx, insertLink, asset.ID, resourceType, resourceID); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
	}

	const markAttached = `
		UPDATE media_assets
		SET status = 'attached', expires_at = NULL
		WHERE id = ANY($1)
	`
	if _, err := tx.Exec(ctx, markAttached, mediaIDs); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	for i := range assets {
		assets[i].Status = model.StatusAttached
		assets[i].ExpiresAt = nil
	}

	return assets, nil
}

// Link attaches existing media to another resource without checking ownership.
// It is used for forwarded chat messages, where the media belongs to the
// original sender. The caller is trusted to enforce domain permissions.
func (r *Repository) Link(
	ctx context.Context,
	mediaIDs []uuid.UUID,
	resourceType string,
	resourceID uuid.UUID,
) ([]model.Asset, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const selectQuery = `SELECT ` + assetColumns + ` FROM media_assets WHERE id = ANY($1) FOR UPDATE`

	rows, err := tx.Query(ctx, selectQuery, mediaIDs)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	assets := make([]model.Asset, 0, len(mediaIDs))
	for rows.Next() {
		asset, scanErr := scanAsset(rows)
		if scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, scanErr)
		}
		assets = append(assets, asset)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	if len(assets) != len(mediaIDs) {
		return nil, repository.ErrNotFound
	}

	for _, asset := range assets {
		if asset.Purpose != model.PurposeChat || asset.Status == model.StatusDeleting {
			return nil, repository.ErrConflict
		}
	}

	const insertLink = `
		INSERT INTO media_links (media_id, resource_type, resource_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (media_id, resource_type, resource_id) DO NOTHING
	`
	for _, asset := range assets {
		if _, err := tx.Exec(ctx, insertLink, asset.ID, resourceType, resourceID); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
	}

	const markAttached = `
		UPDATE media_assets
		SET status = 'attached', expires_at = NULL
		WHERE id = ANY($1)
	`
	if _, err := tx.Exec(ctx, markAttached, mediaIDs); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	for i := range assets {
		assets[i].Status = model.StatusAttached
		assets[i].ExpiresAt = nil
	}

	return assets, nil
}

// Detach removes all links for a resource and returns assets that no longer
// have any references. The caller deletes the corresponding objects and rows.
func (r *Repository) Detach(
	ctx context.Context,
	resourceType string,
	resourceID uuid.UUID,
) ([]model.Asset, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const selectQuery = `
		SELECT ` + assetColumnsAliased + `
		FROM media_assets a
		JOIN media_links l ON l.media_id = a.id
		WHERE l.resource_type = $1 AND l.resource_id = $2
		FOR UPDATE OF a
	`
	rows, err := tx.Query(ctx, selectQuery, resourceType, resourceID)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	assets := make([]model.Asset, 0)
	for rows.Next() {
		asset, scanErr := scanAsset(rows)
		if scanErr != nil {
			rows.Close()
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, scanErr)
		}
		assets = append(assets, asset)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	const deleteLinks = `
		DELETE FROM media_links
		WHERE resource_type = $1 AND resource_id = $2
	`
	if _, err := tx.Exec(ctx, deleteLinks, resourceType, resourceID); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	orphaned := make([]model.Asset, 0, len(assets))
	const hasLinks = `SELECT EXISTS (SELECT 1 FROM media_links WHERE media_id = $1)`
	const markDeleting = `UPDATE media_assets SET status = 'deleting', expires_at = NULL WHERE id = $1`

	for _, asset := range assets {
		var has bool
		if err := tx.QueryRow(ctx, hasLinks, asset.ID).Scan(&has); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
		if has {
			continue
		}

		if _, err := tx.Exec(ctx, markDeleting, asset.ID); err != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
		}
		asset.Status = model.StatusDeleting
		orphaned = append(orphaned, asset)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return orphaned, nil
}

func (r *Repository) Delete(ctx context.Context, mediaID uuid.UUID) error {
	const query = `DELETE FROM media_assets WHERE id = $1`

	if _, err := r.db.Exec(ctx, query, mediaID); err != nil {
		return fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return nil
}

// ClaimForCleanup atomically moves an eligible asset to the deleting state.
// It prevents a concurrent attach from resurrecting an asset that cleanup has
// already selected.
func (r *Repository) ClaimForCleanup(
	ctx context.Context,
	mediaID uuid.UUID,
	now time.Time,
) (bool, error) {
	const query = `
		UPDATE media_assets
		SET status = 'deleting', expires_at = NULL
		WHERE id = $1
		  AND (
		      status = 'deleting'
		      OR (status = 'pending' AND expires_at IS NOT NULL AND expires_at < $2)
		  )
	`

	result, err := r.db.Exec(ctx, query, mediaID, now)
	if err != nil {
		return false, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return result.RowsAffected() == 1, nil
}

func (r *Repository) CleanupCandidates(
	ctx context.Context,
	now time.Time,
	limit int,
) ([]model.Asset, error) {
	const query = `
		SELECT ` + assetColumns + `
		FROM media_assets
		WHERE status = 'deleting'
		   OR (status = 'pending' AND expires_at IS NOT NULL AND expires_at < $1)
		ORDER BY created_at
		LIMIT $2
	`

	rows, err := r.db.Query(ctx, query, now, limit)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}
	defer rows.Close()

	assets := make([]model.Asset, 0)
	for rows.Next() {
		asset, scanErr := scanAsset(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, scanErr)
		}
		assets = append(assets, asset)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%w: %w", repository.ErrDatabase, err)
	}

	return assets, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanAsset(row scanner) (model.Asset, error) {
	var asset model.Asset

	err := row.Scan(
		&asset.ID,
		&asset.OwnerID,
		&asset.Purpose,
		&asset.Visibility,
		&asset.Kind,
		&asset.FileName,
		&asset.Bucket,
		&asset.ObjectKey,
		&asset.ThumbKey,
		&asset.ContentType,
		&asset.SizeBytes,
		&asset.ThumbContentType,
		&asset.ThumbSizeBytes,
		&asset.Width,
		&asset.Height,
		&asset.Status,
		&asset.CreatedAt,
		&asset.ExpiresAt,
	)
	if err != nil {
		return model.Asset{}, err
	}

	return asset, nil
}
