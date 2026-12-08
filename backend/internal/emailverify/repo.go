package emailverify

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Compile-time proof that the pgx implementation satisfies the contract.
var _ Repository = (*PostgresRepository)(nil)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) FindUserByIdentifier(ctx context.Context, identifier string) (*auth.User, error) {
	const query = `
		SELECT ` + auth.UserColumns + `
		FROM users
		WHERE username = $1 OR email = $1
		LIMIT 1
	`

	user, err := auth.ScanUser(r.pool.QueryRow(ctx, query, identifier))
	if errors.Is(err, auth.ErrUserNotFound) {
		return nil, ErrUserNotFound
	}
	return user, err
}

func (r *PostgresRepository) ReplaceToken(ctx context.Context, userID int64, tokenHash string, ttl time.Duration) error {
	const retire = `
		UPDATE email_verification_tokens
		SET used_at = now()
		WHERE user_id = $1 AND used_at IS NULL
	`
	const insert = `
		INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
		VALUES ($1, $2, now() + make_interval(secs => $3))
	`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin replace verification token: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	if _, err := tx.Exec(ctx, retire, userID); err != nil {
		return fmt.Errorf("retire verification tokens: %w", err)
	}
	if _, err := tx.Exec(ctx, insert, userID, tokenHash, ttl.Seconds()); err != nil {
		return fmt.Errorf("insert verification token: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit replace verification token: %w", err)
	}
	return nil
}

func (r *PostgresRepository) FindUserByToken(ctx context.Context, tokenHash string) (*auth.User, error) {
	const query = `
		SELECT ` + auth.UserColumns + `
		FROM users
		WHERE is_active AND id = (
			SELECT user_id FROM email_verification_tokens
			WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		)
	`

	user, err := auth.ScanUser(r.pool.QueryRow(ctx, query, tokenHash))
	if errors.Is(err, auth.ErrUserNotFound) {
		return nil, ErrTokenNotFound
	}
	return user, err
}

// MarkVerified locks the token row, so two submissions of one link serialise.
func (r *PostgresRepository) MarkVerified(ctx context.Context, tokenHash, passwordHash string) error {
	const lockToken = `
		SELECT user_id
		FROM email_verification_tokens
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > now()
		FOR UPDATE
	`
	const verify = `
		UPDATE users
		SET email_verified = TRUE,
		    updated_at     = now()
		WHERE id = $1 AND is_active AND password_hash = $2
	`
	const spendTokens = `
		UPDATE email_verification_tokens
		SET used_at = now()
		WHERE user_id = $1 AND used_at IS NULL
	`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin verify email: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit

	var userID int64
	if err := tx.QueryRow(ctx, lockToken, tokenHash).Scan(&userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrTokenNotFound
		}
		return fmt.Errorf("lock verification token: %w", err)
	}

	tag, err := tx.Exec(ctx, verify, userID, passwordHash)
	if err != nil {
		return fmt.Errorf("mark email verified: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrTokenNotFound
	}

	if _, err := tx.Exec(ctx, spendTokens, userID); err != nil {
		return fmt.Errorf("spend verification tokens: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit verify email: %w", err)
	}
	return nil
}
