-- +goose Up
CREATE TABLE message_attachments (
    message_id UUID     NOT NULL,
    media_id   UUID     NOT NULL,
    position   SMALLINT NOT NULL,

    PRIMARY KEY (message_id, media_id),
    CONSTRAINT uq_message_attachments_position UNIQUE (message_id, position),
    CONSTRAINT fk_message_attachments_message
        FOREIGN KEY (message_id) REFERENCES messages(id) ON DELETE CASCADE,
    CONSTRAINT chk_message_attachments_position CHECK (position >= 0)
);

CREATE INDEX idx_message_attachments_media ON message_attachments (media_id);

-- +goose Down
DROP TABLE IF EXISTS message_attachments;
