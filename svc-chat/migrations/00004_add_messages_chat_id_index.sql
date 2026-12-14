-- +goose Up
CREATE INDEX idx_messages_chat_id_id ON messages (chat_id, id DESC);
-- +goose Down
DROP INDEX IF EXISTS idx_messages_chat_id_id;