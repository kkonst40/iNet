-- +goose Up
CREATE TABLE subscriptions (
    id          UUID      PRIMARY KEY,
    follower_id UUID      NOT NULL,
    followee_id UUID      NOT NULL,
    created_at  TIMESTAMP NOT NULL DEFAULT now(),

    CONSTRAINT uq_subscriptions_pair UNIQUE (follower_id, followee_id),
    CONSTRAINT chk_subscriptions_not_self CHECK (follower_id <> followee_id)
);

-- Lists of "my following" and "my followers", newest first.
CREATE INDEX idx_subscriptions_follower ON subscriptions (follower_id, id DESC);
CREATE INDEX idx_subscriptions_followee ON subscriptions (followee_id, id DESC);

CREATE TABLE posts (
    id             UUID      PRIMARY KEY,
    author_id      UUID      NOT NULL,
    text           TEXT      NOT NULL,
    created_at     TIMESTAMP NOT NULL DEFAULT now(),
    likes_count    INTEGER   NOT NULL DEFAULT 0,
    comments_count INTEGER   NOT NULL DEFAULT 0,

    CONSTRAINT chk_posts_text_not_blank CHECK (btrim(text) <> ''),
    CONSTRAINT chk_posts_text_len CHECK (char_length(text) <= 5000),
    CONSTRAINT chk_posts_likes_nonneg CHECK (likes_count >= 0),
    CONSTRAINT chk_posts_comments_nonneg CHECK (comments_count >= 0)
);

-- Feed and profile reads: newest posts of an author first.
CREATE INDEX idx_posts_author_id ON posts (author_id, id DESC);

CREATE TABLE post_likes (
    post_id    UUID      NOT NULL,
    user_id    UUID      NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT now(),

    PRIMARY KEY (post_id, user_id),
    CONSTRAINT fk_post_likes_post
        FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE
);

-- For future "posts liked by me" queries.
CREATE INDEX idx_post_likes_user_id ON post_likes (user_id, post_id);

CREATE TABLE comments (
    id                UUID      PRIMARY KEY,
    post_id           UUID      NOT NULL,
    author_id         UUID      NOT NULL,
    parent_comment_id UUID      NULL,
    text              TEXT      NOT NULL,
    created_at        TIMESTAMP NOT NULL DEFAULT now(),

    CONSTRAINT fk_comments_post
        FOREIGN KEY (post_id) REFERENCES posts(id) ON DELETE CASCADE,

    -- Target of the composite foreign key below.
    CONSTRAINT uq_comments_id_post UNIQUE (id, post_id),

    -- A parent must belong to the same post. Deleting a comment cascades
    -- to its whole subtree.
    CONSTRAINT fk_comments_parent_same_post
        FOREIGN KEY (parent_comment_id, post_id)
        REFERENCES comments (id, post_id)
        ON DELETE CASCADE,

    CONSTRAINT chk_comments_parent_not_self
        CHECK (parent_comment_id IS NULL OR parent_comment_id <> id),

    CONSTRAINT chk_comments_text_not_blank CHECK (btrim(text) <> ''),
    CONSTRAINT chk_comments_text_len CHECK (char_length(text) <= 2000)
);

-- Root comments of a post and comment counts by post (post_id prefix).
CREATE INDEX idx_comments_post_parent
    ON comments (post_id, parent_comment_id, id DESC);

-- Recursive tree traversal and cascade by parent_comment_id.
CREATE INDEX idx_comments_parent
    ON comments (parent_comment_id, id)
    WHERE parent_comment_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS comments;
DROP TABLE IF EXISTS post_likes;
DROP TABLE IF EXISTS posts;
DROP TABLE IF EXISTS subscriptions;
