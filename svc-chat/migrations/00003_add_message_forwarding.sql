-- +goose Up
ALTER TABLE messages
ADD COLUMN forwarded_from_user_id UUID NULL;
-- +goose Down
ALTER TABLE messages DROP COLUMN IF EXISTS forwarded_from_user_id;