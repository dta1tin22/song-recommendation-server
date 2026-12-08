-- Email verification links sent after registration. As with password reset, only
-- the SHA-256 hex digest of the 256-bit token is stored, a token is single-use
-- (used_at) and it expires (expires_at).

CREATE TABLE email_verification_tokens (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash CHAR(64) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- Also serves the lookup by hash when a link is opened.
    CONSTRAINT email_verification_tokens_token_hash_key UNIQUE (token_hash)
);

-- Sending a new link retires the user's earlier unused links.
CREATE INDEX email_verification_tokens_user_id_idx ON email_verification_tokens (user_id);
