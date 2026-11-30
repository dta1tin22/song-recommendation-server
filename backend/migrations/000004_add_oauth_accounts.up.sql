-- Google sign-in adds an external identity table and makes the local password
-- optional: a user created through Google has no password hash.
--
-- Existing hashes are untouched; DROP NOT NULL only widens what the column
-- accepts, so every password account keeps working unchanged.

ALTER TABLE users ALTER COLUMN password_hash DROP NOT NULL;

CREATE TABLE oauth_accounts (
    id               BIGSERIAL PRIMARY KEY,
    user_id          BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider         VARCHAR(32) NOT NULL,
    provider_user_id VARCHAR(255) NOT NULL,
    email            VARCHAR(255) NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- A user has at most one external identity. This also indexes user_id.
    CONSTRAINT oauth_accounts_user_id_key UNIQUE (user_id),

    -- One Google account maps to exactly one user. This also serves lookups
    -- by (provider, provider_user_id).
    CONSTRAINT oauth_accounts_provider_provider_user_id_key
        UNIQUE (provider, provider_user_id),

    CONSTRAINT oauth_accounts_provider_check CHECK (provider IN ('google'))
);
