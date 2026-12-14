-- +goose Up
ALTER TABLE profiles
    ADD COLUMN photo_thumb_key TEXT;

-- +goose Down
ALTER TABLE profiles
    DROP COLUMN IF EXISTS photo_thumb_key;
