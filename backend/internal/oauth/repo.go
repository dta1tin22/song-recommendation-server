package oauth

import (
	"context"
	"errors"
	"fmt"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgreSQL SQLSTATE and the constraint names the migration creates. Matching
// on names (not error text) keeps the mapping stable across locales and
// versions, the same way auth/repo.go maps users_*_key.
const (
	sqlStateUniqueViolation = "23505"

	constraintUsersUsernameKey = "users_username_key"
	constraintUsersEmailKey    = "users_email_key"

	constraintOAuthUserID         = "oauth_accounts_user_id_key"
	constraintOAuthProviderUserID = "oauth_accounts_provider_provider_user_id_key"
)

// Compile-time proof that the pgx implementation satisfies the contract.
var _ Repository = (*PostgresRepository)(nil)

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

// GetUserByProvider joins through the subquery instead of a JOIN so the shared
// auth.UserColumns list stays unambiguous (oauth_accounts has its own id, email
// and created_at). No row means either no link or no user; both are reported as
// ErrAccountNotFound, which is the only thing the decision tree needs.
func (r *PostgresRepository) GetUserByProvider(ctx context.Context, provider, providerUserID string) (*auth.User, error) {
	const query = `
		SELECT ` + auth.UserColumns + `
		FROM users
		WHERE id = (
			SELECT user_id FROM oauth_accounts
			WHERE provider = $1 AND provider_user_id = $2
		)
	`

	user, err := auth.ScanUser(r.pool.QueryRow(ctx, query, provider, providerUserID))
	if err != nil {
		if errors.Is(err, auth.ErrUserNotFound) {
			return nil, ErrAccountNotFound
		}
		return nil, fmt.Errorf("get user by provider: %w", err)
	}

	return user, nil
}

// GetUserByEmail finds the local account that owns the address; the service
// decides whether it may be linked.
func (r *PostgresRepository) GetUserByEmail(ctx context.Context, email string) (*auth.User, error) {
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
		return nil, fmt.Errorf("get user by email: %w", err)
	}

	return user, nil
}

// GetUserByID backs the /exchange step, where the account may have been
// deactivated or deleted since the callback.
func (r *PostgresRepository) GetUserByID(ctx context.Context, id int64) (*auth.User, error) {
	const query = `
		SELECT ` + auth.UserColumns + `
		FROM users
		WHERE id = $1
	`

	user, err := auth.ScanUser(r.pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, auth.ErrUserNotFound) {
			return nil, ErrUserNotFound
		}
		return nil, fmt.Errorf("get user by id: %w", err)
	}

	return user, nil
}

// CreateUserWithAccount inserts the user and its external identity in one
// transaction. Either both rows exist or neither does.
//
// The users INSERT lives here rather than in auth because the transaction spans
// both tables; it must stay in sync with auth's userColumns/scanUser shape.
// password_hash is explicitly NULL: a new Google user has no local password
// until they choose one through auth.Service.SetPassword.
func (r *PostgresRepository) CreateUserWithAccount(ctx context.Context, user *auth.User, account *Account) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("create oauth user: begin: %w", err)
	}
	// Rollback is a no-op once the transaction has been committed.
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const insertUser = `
		INSERT INTO users (username, email, password_hash, role, is_active, email_verified)
		VALUES ($1, $2, NULL, $3, $4, $5)
		RETURNING id, created_at, updated_at
	`

	if err := tx.QueryRow(ctx, insertUser,
		user.Username,
		user.Email,
		user.Role,
		user.IsActive,
		user.EmailVerified,
	).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt); err != nil {
		return mapCreateError(err)
	}

	const insertAccount = `
		INSERT INTO oauth_accounts (user_id, provider, provider_user_id, email)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at
	`

	if err := tx.QueryRow(ctx, insertAccount,
		user.ID,
		account.Provider,
		account.ProviderUserID,
		account.Email,
	).Scan(&account.ID, &account.CreatedAt); err != nil {
		return mapCreateError(err)
	}
	account.UserID = user.ID

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("create oauth user: commit: %w", err)
	}

	return nil
}

// LinkAccount re-checks is_active and email_verified in the statement itself.
func (r *PostgresRepository) LinkAccount(ctx context.Context, account *Account) error {
	const query = `
		INSERT INTO oauth_accounts (user_id, provider, provider_user_id, email)
		SELECT id, $2, $3, $4 FROM users
		WHERE id = $1 AND is_active AND email_verified
		RETURNING id, created_at
	`

	err := r.pool.QueryRow(ctx, query,
		account.UserID,
		account.Provider,
		account.ProviderUserID,
		account.Email,
	).Scan(&account.ID, &account.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return mapCreateError(err)
	}
	return nil
}

// DeletePendingUser repeats the "never verified, never used" test in SQL, so a
// verification that lands first wins.
func (r *PostgresRepository) DeletePendingUser(ctx context.Context, userID int64) error {
	const query = `
		DELETE FROM users
		WHERE id = $1 AND role = 'user' AND is_active
		  AND NOT email_verified AND last_login_at IS NULL
	`

	tag, err := r.pool.Exec(ctx, query, userID)
	if err != nil {
		return fmt.Errorf("delete pending user: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	return nil
}

// mapCreateError translates the constraint names this transaction can hit into
// local sentinels. Anything unmapped stays loud so a new constraint is never
// misreported as a username or email conflict.
func mapCreateError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == sqlStateUniqueViolation {
		switch pgErr.ConstraintName {
		case constraintUsersUsernameKey:
			return fmt.Errorf("create oauth user: %w", ErrUsernameConflict)
		case constraintUsersEmailKey:
			return fmt.Errorf("create oauth user: %w", ErrEmailConflict)
		case constraintOAuthProviderUserID:
			return fmt.Errorf("create oauth user: %w", ErrProviderAccountConflict)
		case constraintOAuthUserID:
			return fmt.Errorf("create oauth user: %w", ErrUserAccountConflict)
		default:
			return fmt.Errorf("create oauth user: unhandled unique violation on constraint %q: %w", pgErr.ConstraintName, err)
		}
	}

	return fmt.Errorf("create oauth user: %w", err)
}
