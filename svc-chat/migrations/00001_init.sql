-- +goose Up
CREATE TYPE user_role AS ENUM ('common', 'admin', 'owner');
CREATE TABLE chats (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    is_group BOOLEAN NOT NULL,
    last_message_at TIMESTAMP NOT NULL DEFAULT now()
);
CREATE TABLE chatusers (
    user_id UUID NOT NULL,
    chat_id UUID NOT NULL,
    role user_role NOT NULL DEFAULT 'common',
    PRIMARY KEY (user_id, chat_id),
    CONSTRAINT fk_chatusers_chat FOREIGN KEY (chat_id) REFERENCES chats(id) ON DELETE CASCADE
);
CREATE TABLE messages (
    id UUID PRIMARY KEY,
    user_id UUID NOT NULL,
    chat_id UUID NOT NULL,
    text TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT now(),
    CONSTRAINT fk_messages_user FOREIGN KEY (user_id, chat_id) REFERENCES chatusers(user_id, chat_id) ON DELETE CASCADE,
    CONSTRAINT fk_messages_chat FOREIGN KEY (chat_id) REFERENCES chats(id) ON DELETE CASCADE
);
CREATE INDEX idx_chatusers_chat_id ON chatusers(chat_id);
CREATE INDEX idx_messages_chat_id ON messages(chat_id);
CREATE INDEX idx_messages_user_chat ON messages(user_id, chat_id);
CREATE INDEX idx_messages_created_at ON messages(created_at);
CREATE INDEX idx_chats_last_action ON chats(last_message_at DESC);
-- +goose Down
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS chatusers;
DROP TABLE IF EXISTS chats;
DROP TYPE IF EXISTS user_role;