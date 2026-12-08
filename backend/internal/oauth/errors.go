package oauth

import "errors"

// Repository sentinels. These never reach the handler: the service translates
// them into the domain errors below, exactly like auth's repository errors.
var (
	// ErrAccountNotFound means no oauth_accounts row matches (provider, sub).
	ErrAccountNotFound = errors.New("oauth account not found")

	// ErrUserNotFound means the users lookup matched no row.
	ErrUserNotFound = errors.New("user not found")

	// Unique-violation translations from users and oauth_accounts.
	ErrUsernameConflict        = errors.New("username already taken")
	ErrEmailConflict           = errors.New("email already registered")
	ErrProviderAccountConflict = errors.New("provider account already linked")
	ErrUserAccountConflict     = errors.New("user already has an external identity")
)

// Domain errors returned by the service. Only the handler maps them to a
// frontend ?error= code.
var (
	// ErrInvalidState covers a missing, tampered, expired or mismatched state.
	ErrInvalidState = errors.New("invalid oauth state")

	// ErrOAuthExchangeFailed means Google rejected the code exchange.
	ErrOAuthExchangeFailed = errors.New("oauth code exchange failed")

	// ErrInvalidIDToken covers a missing, unverifiable or incomplete ID token.
	ErrInvalidIDToken = errors.New("invalid id token")

	// ErrEmailNotVerified means Google reported email_verified == false.
	ErrEmailNotVerified = errors.New("email not verified")

	// ErrAccountConflict means the Google email already belongs to a local
	// account that cannot be linked safely.
	ErrAccountConflict = errors.New("account conflict")

	// ErrAccountUnverified means a used local account owns the email but never
	// verified it. Its owner must log in and verify first.
	ErrAccountUnverified = errors.New("account email unverified")

	// ErrAccountDisabled means the matched local account is inactive.
	ErrAccountDisabled = errors.New("account disabled")

	// ErrInvalidLoginCode means the one-time code is unknown, expired or
	// already consumed.
	ErrInvalidLoginCode = errors.New("invalid login code")
)
