package emailverify

import (
	"context"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
)

// Repository is the persistence contract of email verification. Only token
// hashes cross this boundary.
type Repository interface {
	// FindUserByIdentifier matches the (already normalised) username or email,
	// or returns ErrUserNotFound.
	FindUserByIdentifier(ctx context.Context, identifier string) (*auth.User, error)

	// ReplaceToken retires every unused token of the user and stores a new one
	// that expires ttl from now, atomically.
	ReplaceToken(ctx context.Context, userID int64, tokenHash string, ttl time.Duration) error

	// FindUserByToken returns the active account behind an unused, unexpired
	// token without spending it, or ErrTokenNotFound.
	FindUserByToken(ctx context.Context, tokenHash string) (*auth.User, error)

	// MarkVerified spends the token and marks the email verified in one
	// transaction, only while the account still has passwordHash, the hash the
	// caller proved knowledge of. Otherwise it returns ErrTokenNotFound and
	// changes nothing.
	MarkVerified(ctx context.Context, tokenHash, passwordHash string) error
}
