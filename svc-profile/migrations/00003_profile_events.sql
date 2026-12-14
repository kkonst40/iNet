-- +goose Up
ALTER TABLE profiles
    ADD COLUMN revision BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN source_login_version BIGINT NOT NULL DEFAULT 0;

ALTER TABLE profiles
    ADD CONSTRAINT profiles_revision_non_negative
        CHECK (revision >= 0),
    ADD CONSTRAINT profiles_source_login_version_non_negative
        CHECK (source_login_version >= 0);

CREATE TABLE profile_outbox (
    id              UUID PRIMARY KEY,
    event_type      VARCHAR(64) NOT NULL,
    schema_version  SMALLINT NOT NULL,
    message_key     TEXT NOT NULL,
    payload         JSONB NOT NULL,
    occurred_at     TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at    TIMESTAMPTZ,
    attempts        INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_error      TEXT,

    CONSTRAINT profile_outbox_attempts_non_negative CHECK (attempts >= 0)
);

CREATE INDEX profile_outbox_pending_idx
    ON profile_outbox (next_attempt_at, created_at)
    WHERE published_at IS NULL;

-- +goose Down
DROP TABLE IF EXISTS profile_outbox;
ALTER TABLE profiles
    DROP CONSTRAINT IF EXISTS profiles_source_login_version_non_negative,
    DROP CONSTRAINT IF EXISTS profiles_revision_non_negative,
    DROP COLUMN IF EXISTS source_login_version,
    DROP COLUMN IF EXISTS revision;
