-- +goose Up
-- Photo-only posts are allowed, so the database no longer requires text.
ALTER TABLE posts DROP CONSTRAINT IF EXISTS chk_posts_text_not_blank;

CREATE TABLE post_photos (
    post_id  UUID     NOT NULL,
    media_id UUID     NOT NULL,
    position SMALLINT NOT NULL,

    PRIMARY KEY (post_id, media_id),
    CONSTRAINT uq_post_photos_position UNIQUE (post_id, position),
    CONSTRAINT fk_post_photos_post
        FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,
    CONSTRAINT chk_post_photos_position CHECK (position >= 0)
);

CREATE INDEX idx_post_photos_post ON post_photos (post_id, position);

-- +goose Down
DROP TABLE IF EXISTS post_photos;
ALTER TABLE posts ADD CONSTRAINT chk_posts_text_not_blank CHECK (btrim(text) <> '');
