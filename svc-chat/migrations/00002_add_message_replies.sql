-- +goose Up
ALTER TABLE messages
ADD COLUMN reply_to_message_id UUID NULL;

ALTER TABLE messages
ADD CONSTRAINT fk_messages_reply
FOREIGN KEY (reply_to_message_id)
REFERENCES messages(id)
ON DELETE SET NULL;

ALTER TABLE messages
ADD CONSTRAINT chk_messages_reply_not_self
CHECK (reply_to_message_id IS NULL OR reply_to_message_id <> id);

CREATE INDEX idx_messages_reply_to_message_id
ON messages(reply_to_message_id)
WHERE reply_to_message_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_messages_reply_to_message_id;

ALTER TABLE messages
DROP CONSTRAINT IF EXISTS chk_messages_reply_not_self;

ALTER TABLE messages
DROP CONSTRAINT IF EXISTS fk_messages_reply;

ALTER TABLE messages
DROP COLUMN IF EXISTS reply_to_message_id;
