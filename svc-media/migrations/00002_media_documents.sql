-- +goose Up
ALTER TABLE media_assets
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'image',
    ADD COLUMN file_name TEXT NOT NULL DEFAULT '';

ALTER TABLE media_assets
    ADD CONSTRAINT chk_media_assets_kind CHECK (kind IN ('image', 'document'));

ALTER TABLE media_assets
    DROP CONSTRAINT chk_media_assets_thumb_size,
    DROP CONSTRAINT chk_media_assets_width,
    DROP CONSTRAINT chk_media_assets_height;

ALTER TABLE media_assets
    ADD CONSTRAINT chk_media_assets_dimensions CHECK (
        (kind = 'image' AND thumb_size_bytes > 0 AND width > 0 AND height > 0)
        OR (kind = 'document' AND thumb_size_bytes = 0 AND width = 0 AND height = 0)
    );

-- +goose Down
ALTER TABLE media_assets DROP CONSTRAINT chk_media_assets_dimensions;
ALTER TABLE media_assets DROP CONSTRAINT chk_media_assets_kind;

ALTER TABLE media_assets
    ADD CONSTRAINT chk_media_assets_thumb_size CHECK (thumb_size_bytes > 0),
    ADD CONSTRAINT chk_media_assets_width CHECK (width > 0),
    ADD CONSTRAINT chk_media_assets_height CHECK (height > 0);

ALTER TABLE media_assets
    DROP COLUMN file_name,
    DROP COLUMN kind;
