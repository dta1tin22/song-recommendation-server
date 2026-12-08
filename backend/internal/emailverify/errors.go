package emailverify

import "errors"

var (
	// ErrUserNotFound is returned by the repository when no account matches.
	// A resend swallows it, so the answer never says whether one exists.
	ErrUserNotFound = errors.New("user not found")

	// ErrTokenNotFound is returned by the repository when a token cannot be
	// used: unknown, spent, expired, or its account is gone or deactivated.
	ErrTokenNotFound = errors.New("verification token not found")

	// ErrInvalidToken is returned for every reason a link cannot be used.
	ErrInvalidToken = errors.New("invalid verification token")
)
