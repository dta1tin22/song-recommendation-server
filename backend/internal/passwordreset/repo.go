package passwordreset

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// FindUserByEmail reads the account through the shared auth column contract, so
// a new users column cannot desync this query from the scan.
func (r *PostgresRepository) FindUserByEmail(ctx context.Context, email string) (*auth.User, error) {
	const query = `
		SELECT ` + auth.UserColumns + `
		FROM users
		WHERE email = $1
	`

	user, err := auth.ScanUser(r.pool.QueryRow(ctx, query, email))
	if err != nil {
		if errors.Is(err, auth.ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}

	return user, nil
}

// ReplaceToken retires the user's unused tokens and inserts the new one in a
// single transaction, so there is never a moment with two live links or none.
// The expiry is evaluated by PostgreSQL (now() + interval), like the lockout.
func (r *PostgresRepository) ReplaceToken(ctx context.Context, userID int64, tokenHash string, ttl time.Duration) error {
	const retire = `
		UPDATE password_reset_tokens
		SET used_at = now()
		WHERE user_id = $1 AND used_at IS NULL
	`
	const insert = `
		INSERT INTO password_reset_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, now() + make_interval(secs => $3))
	`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin replace reset token: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	if _, err := tx.Exec(ctx, retire, userID); err != nil {
		return fmt.Errorf("retire reset tokens: %w", err)
	}
	if _, err := tx.Exec(ctx, insert, userID, tokenHash, ttl.Seconds()); err != nil {
		return fmt.Errorf("insert reset token: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit replace reset token: %w", err)
	}
	return nil
}

// ResetPassword spends a token and changes the password atomically. The token
// row is locked FOR UPDATE, so two concurrent submissions of the same link
// serialise and exactly one of them wins.
func (r *PostgresRepository) ResetPassword(ctx context.Context, tokenHash, passwordHash string) error {
	const lockToken = `
		SELECT user_id
		FROM password_reset_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		FOR UPDATE
	`
	// is_active guards a deactivated account: RequireAuth never re-checks it, so
	// a reset must not become a way back in.
	const updatePassword = `
		UPDATE users
		SET password_hash = $2,
		    email_verified = TRUE,
		    failed_logins = 0,
		    locked_until  = NULL,
		    updated_at    = now()
		WHERE id = $1 AND is_active
	`
	const spendTokens = `
		UPDATE password_reset_tokens
		SET used_at = now()
		WHERE user_id = $1 AND used_at IS NULL
	`
	const endSessions = `DELETE FROM refresh_tokens WHERE user_id = $1`
	// An account whose address was never verified may have been created by
	// someone else; its API keys must not outlive the owner taking it over.
	const revokeUnverifiedKeys = `
		UPDATE api_keys
		SET revoked_at = now()
		WHERE user_id = $1 AND revoked_at IS NULL
		  AND EXISTS (SELECT 1 FROM users WHERE id = $1 AND NOT email_verified)
	`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin reset password: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	var userID int64
	if err := tx.QueryRow(ctx, lockToken, tokenHash).Scan(&userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTokenNotFound
		}
		return fmt.Errorf("lock reset token: %w", err)
	}

	// Before the update below marks the address verified.
	if _, err := tx.Exec(ctx, revokeUnverifiedKeys, userID); err != nil {
		return fmt.Errorf("revoke api keys: %w", err)
	}

	tag, err := tx.Exec(ctx, updatePassword, userID, passwordHash)
	if err != nil {
		return fmt.Errorf("update password: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTokenNotFound
	}

	if _, err := tx.Exec(ctx, spendTokens, userID); err != nil {
		return fmt.Errorf("spend reset tokens: %w", err)
	}
	if _, err := tx.Exec(ctx, endSessions, userID); err != nil {
		return fmt.Errorf("end sessions: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit reset password: %w", err)
	}
	return nil
}
