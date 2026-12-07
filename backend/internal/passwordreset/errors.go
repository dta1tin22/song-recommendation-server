package passwordreset

import "errors"

var (
	// ErrUserNotFound is returned by the repository when no account has the
	// given email. The service swallows it: a reset request must look the same
	// whether or not the address is registered.
	ErrUserNotFound = errors.New("user not found")

	// ErrTokenNotFound is returned by the repository when a reset token cannot
	// be spent: unknown, already used, expired, or its account is gone or
	// deactivated. The service collapses all of those into ErrInvalidResetToken.
	ErrTokenNotFound = errors.New("reset token not found")

	// ErrInvalidResetToken is returned for every reason a reset link cannot be
	// used, so the endpoint cannot be used to probe which tokens ever existed.
	ErrInvalidResetToken = errors.New("invalid reset token")
)
