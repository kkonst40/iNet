-- +goose Up
CREATE TABLE profiles (
    user_id    UUID         PRIMARY KEY,
    login      VARCHAR(20)  NOT NULL,
    nickname   VARCHAR(128) NOT NULL,
    bio        TEXT,
    birth_date DATE,
    photo_key  TEXT,
    created_at TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ  NOT NULL DEFAULT now(),

    CONSTRAINT chk_profiles_login_not_blank
        CHECK (btrim(login) <> ''),
    CONSTRAINT chk_profiles_nickname_not_blank
        CHECK (btrim(nickname) <> ''),
    CONSTRAINT chk_profiles_bio_len
        CHECK (bio IS NULL OR char_length(bio) <= 2000)
);

-- Profiles are looked up by login (GET /profiles/by-login). Logins are not
-- unique here: SSO owns login uniqueness, this table is a synchronized copy.
CREATE INDEX idx_profiles_login ON profiles (login);

-- +goose Down
DROP TABLE IF EXISTS profiles;
