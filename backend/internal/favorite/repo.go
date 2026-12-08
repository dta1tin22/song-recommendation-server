package favorite

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Repository stores favorites. Every method is scoped to one user.
type Repository interface {
	// List returns up to limit favorites after skipping offset, newest first.
	List(ctx context.Context, userID int64, limit, offset int) ([]Favorite, error)
	// All returns every favorite, newest first.
	All(ctx context.Context, userID int64) ([]Favorite, error)
	// Add marks a track. Marking it again succeeds, even at the limit. It
	// returns ErrTrackNotFound or ErrLimitReached.
	Add(ctx context.Context, userID, trackID int64, limit int) error
	// Remove succeeds when there is nothing to remove.
	Remove(ctx context.Context, userID, trackID int64) error
}

type PostgresRepository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{pool: pool}
}

const selectFavorites = `
	SELECT t.id, t.title, t.artist_display, f.created_at
	FROM favorite_tracks f
	JOIN tracks t ON t.id = f.track_id
	WHERE f.user_id = $1
	ORDER BY f.created_at DESC, f.track_id DESC
`

func (r *PostgresRepository) List(ctx context.Context, userID int64, limit, offset int) ([]Favorite, error) {
	return r.query(ctx, selectFavorites+` LIMIT $2 OFFSET $3`, userID, limit, offset)
}

func (r *PostgresRepository) All(ctx context.Context, userID int64) ([]Favorite, error) {
	return r.query(ctx, selectFavorites, userID)
}

func (r *PostgresRepository) query(ctx context.Context, sql string, args ...any) ([]Favorite, error) {
	rows, err := r.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}
	defer rows.Close()

	favorites := []Favorite{}
	for rows.Next() {
		var f Favorite
		if err := rows.Scan(&f.ID, &f.Title, &f.ArtistDisplay, &f.FavoritedAt); err != nil {
			return nil, fmt.Errorf("list favorites: scan row: %w", err)
		}
		favorites = append(favorites, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list favorites: %w", err)
	}

	return favorites, nil
}

// foreignKeyViolation is the SQLSTATE for a reference to a missing row.
const foreignKeyViolation = "23503"

func (r *PostgresRepository) Add(ctx context.Context, userID, trackID int64, limit int) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("add favorite: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Serialises one user's additions, so concurrent requests cannot both pass
	// the count below.
	var locked int64
	if err := tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID).Scan(&locked); err != nil {
		return fmt.Errorf("add favorite: lock user: %w", err)
	}

	var (
		count  int
		marked bool
	)
	const countQuery = `
		SELECT count(*), COALESCE(bool_or(track_id = $2), false)
		FROM favorite_tracks
		WHERE user_id = $1
	`
	if err := tx.QueryRow(ctx, countQuery, userID, trackID).Scan(&count, &marked); err != nil {
		return fmt.Errorf("add favorite: count: %w", err)
	}
	if marked {
		return nil
	}
	if count >= limit {
		return ErrLimitReached
	}

	if _, err := tx.Exec(ctx, `INSERT INTO favorite_tracks (user_id, track_id) VALUES ($1, $2)`, userID, trackID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
			return ErrTrackNotFound
		}

		return fmt.Errorf("add favorite: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("add favorite: commit: %w", err)
	}

	return nil
}

func (r *PostgresRepository) Remove(ctx context.Context, userID, trackID int64) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM favorite_tracks WHERE user_id = $1 AND track_id = $2`, userID, trackID); err != nil {
		return fmt.Errorf("remove favorite: %w", err)
	}

	return nil
}
