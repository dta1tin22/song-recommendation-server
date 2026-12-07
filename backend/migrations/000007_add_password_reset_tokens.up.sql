-- Password reset links. The emailed token is a 256-bit random value; only its
-- SHA-256 hex digest is stored, so a leaked database cannot be replayed.
--
-- A token is single-use (used_at is stamped when it is spent) and short-lived
-- (expires_at). Rows are kept after use for audit; they are never read again.

CREATE TABLE password_reset_tokens (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash CHAR(64) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- Also serves the lookup by hash when a link is opened.
    CONSTRAINT password_reset_tokens_token_hash_key UNIQUE (token_hash)
);

-- Requesting a new link retires the user's earlier unused links.
CREATE INDEX password_reset_tokens_user_id_idx ON password_reset_tokens (user_id);
