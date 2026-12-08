package auth

import (
	"context"
	"time"
)

// VerificationSender mails a newly registered account its verification link. It
// is implemented by the emailverify feature, which imports auth, not the
// reverse.
type VerificationSender interface {
	SendVerification(ctx context.Context, userID int64, email string) error
}

// UserRepository is the persistence contract the auth service depends on. It is
// an interface so handlers/services can be tested against fakes without a
// database, and so the pgx implementation stays swappable.
type UserRepository interface {
	CreateUser(ctx context.Context, user *User) error

	// GetUserByIdentifier matches either the username or the email column. Both
	// are stored lower-case, so the service normalises the identifier first.
	GetUserByIdentifier(ctx context.Context, identifier string) (*User, error)

	GetUserByID(ctx context.Context, id int64) (*User, error)

	// RecordFailedLogin applies the brute-force throttle policy supplied by the
	// service. The repository owns atomicity; the service owns the threshold.
	RecordFailedLogin(ctx context.Context, userID int64, maxAttempts int16, lockDuration time.Duration) error

	// RecordSuccessfulLogin clears throttle state and stamps last_login_at.
	RecordSuccessfulLogin(ctx context.Context, userID int64) error

	// UpdatePassword replaces the stored hash and clears the throttle state.
	// It returns ErrUserNotFound when the row no longer exists.
	UpdatePassword(ctx context.Context, userID int64, passwordHash string) error

	// SetInitialPassword stores a hash only when the account is active, has no
	// password yet and last signed in within maxLoginAge, and clears the
	// throttle state. It reports whether the row was written.
	SetInitialPassword(ctx context.Context, userID int64, passwordHash string, maxLoginAge time.Duration) (bool, error)
}

// RefreshTokenRepository is the persistence contract for refresh-token sessions.
// Only hashes cross this boundary: the raw token never reaches the database.
type RefreshTokenRepository interface {
	Create(ctx context.Context, token *RefreshToken) error
	GetByHash(ctx context.Context, hash string) (*RefreshToken, error)

	// DeleteByHash is idempotent so logout can be repeated safely.
	DeleteByHash(ctx context.Context, hash string) error

	// Rotate atomically consumes oldHash and stores newToken.
	Rotate(ctx context.Context, oldHash string, newToken *RefreshToken) error
}
