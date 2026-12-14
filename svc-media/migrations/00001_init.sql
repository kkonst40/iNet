-- +goose Up
CREATE TABLE media_assets (
    id                  UUID        PRIMARY KEY,
    owner_id            UUID        NOT NULL,
    purpose             TEXT        NOT NULL,
    visibility          TEXT        NOT NULL,
    bucket              TEXT        NOT NULL,
    object_key          TEXT        NOT NULL,
    thumb_key           TEXT        NOT NULL,
    content_type        TEXT        NOT NULL,
    size_bytes          BIGINT      NOT NULL,
    thumb_content_type  TEXT        NOT NULL,
    thumb_size_bytes    BIGINT      NOT NULL,
    width               INTEGER     NOT NULL,
    height              INTEGER     NOT NULL,
    status              TEXT        NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at          TIMESTAMPTZ NULL,

    CONSTRAINT chk_media_assets_purpose CHECK (purpose IN ('post', 'chat')),
    CONSTRAINT chk_media_assets_visibility CHECK (visibility IN ('public', 'private')),
    CONSTRAINT chk_media_assets_status CHECK (status IN ('pending', 'attached', 'deleting')),
    CONSTRAINT chk_media_assets_size CHECK (size_bytes > 0),
    CONSTRAINT chk_media_assets_thumb_size CHECK (thumb_size_bytes > 0),
    CONSTRAINT chk_media_assets_width CHECK (width > 0),
    CONSTRAINT chk_media_assets_height CHECK (height > 0)
);

CREATE INDEX idx_media_assets_owner_created ON media_assets (owner_id, created_at DESC);
CREATE INDEX idx_media_assets_cleanup ON media_assets (status, expires_at)
    WHERE status IN ('pending', 'deleting');

CREATE TABLE media_links (
    media_id      UUID        NOT NULL,
    resource_type TEXT        NOT NULL,
    resource_id   UUID        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (media_id, resource_type, resource_id),
    CONSTRAINT fk_media_links_asset
        FOREIGN KEY (media_id) REFERENCES media_assets(id) ON DELETE CASCADE,
    CONSTRAINT chk_media_links_resource_type
        CHECK (resource_type IN ('post', 'chat_message'))
);

CREATE INDEX idx_media_links_resource ON media_links (resource_type, resource_id);

-- +goose Down
DROP TABLE IF EXISTS media_links;
DROP TABLE IF EXISTS media_assets;
