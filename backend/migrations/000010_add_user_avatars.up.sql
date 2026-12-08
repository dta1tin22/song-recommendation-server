-- One avatar per user, kept apart from users so login queries never carry image
-- bytes. The API stores only JPEGs it has re-encoded itself.
CREATE TABLE user_avatars (
    user_id    BIGINT      PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    image      BYTEA       NOT NULL CHECK (octet_length(image) <= 1048576),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
