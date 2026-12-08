package avatar

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository stores at most one image per user.
type Repository interface {
	// Get returns ErrNotFound when the user has no avatar.
	Get(ctx context.Context, userID int64) ([]byte, error)
	// Save creates or replaces the user's avatar.
	Save(ctx context.Context, userID int64, image []byte) error
	// Delete succeeds when there is nothing to delete.
	Delete(ctx context.Context, userID int64) error
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

func (r *PostgresRepository) Get(ctx context.Context, userID int64) ([]byte, error) {
	var image []byte
	err := r.pool.QueryRow(ctx, `SELECT image FROM user_avatars WHERE user_id = $1`, userID).Scan(&image)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get avatar: %w", err)
	}

	return image, nil
}

func (r *PostgresRepository) Save(ctx context.Context, userID int64, image []byte) error {
	const query = `
		INSERT INTO user_avatars (user_id, image)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET image = EXCLUDED.image, updated_at = now()
	`
	if _, err := r.pool.Exec(ctx, query, userID, image); err != nil {
		return fmt.Errorf("save avatar: %w", err)
	}

	return nil
}

func (r *PostgresRepository) Delete(ctx context.Context, userID int64) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM user_avatars WHERE user_id = $1`, userID); err != nil {
		return fmt.Errorf("delete avatar: %w", err)
	}

	return nil
}
