-- Removing the table also removes the only evidence that a user was created
-- through Google. Those users have password_hash IS NULL, so the original
-- NOT NULL cannot be restored without deleting or rewriting them:
--
--   ALTER TABLE users ALTER COLUMN password_hash SET NOT NULL;
--
-- is intentionally left commented out. Restore it only after every Google-only
-- account has been removed or given a password.

DROP TABLE IF EXISTS oauth_accounts;
