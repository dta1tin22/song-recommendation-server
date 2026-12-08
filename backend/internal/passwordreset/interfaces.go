package passwordreset

import (
	"context"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
)

// Repository is the persistence contract of the reset flow. It is an interface
// so the service can be tested against a fake without a database. Only token
// hashes cross this boundary: the raw token never reaches the database.
type Repository interface {
	// FindUserByEmail returns the account with the given (already normalised)
	// email, or ErrUserNotFound.
	FindUserByEmail(ctx context.Context, email string) (*auth.User, error)

	// ReplaceToken retires every unused token of the user and stores a new one
	// that expires ttl from now, atomically. At most one link is live per user.
	// The expiry is computed by the database so it does not depend on the
	// application's clock.
	ReplaceToken(ctx context.Context, userID int64, tokenHash string, ttl time.Duration) error

	// ResetPassword spends the token and applies the new password in one
	// transaction:
	//   - the token must be unused, unexpired and belong to an active account;
	//   - the password hash is replaced and the login lockout is cleared;
	//   - the email is marked verified (the link proves it), and if it was not
	//     before, the account's API keys are revoked;
	//   - every refresh token of the user is deleted, ending all sessions;
	//   - the token (and any other unused token of the user) is marked used.
	// It returns ErrTokenNotFound, changing nothing, when the token cannot be
	// spent.
	ResetPassword(ctx context.Context, tokenHash, passwordHash string) error
}
