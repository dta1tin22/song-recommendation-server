package oauth

import (
	"context"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
)

// Repository is the persistence contract the oauth service depends on. It is an
// interface so the service can be tested against an in-memory fake without a
// database.
type Repository interface {
	// GetUserByProvider returns the local user linked to (provider, sub).
	// It returns ErrAccountNotFound when no link exists.
	GetUserByProvider(ctx context.Context, provider, providerUserID string) (*auth.User, error)

	// LinkAccount attaches an external identity to an existing active account
	// whose email is verified, or returns ErrUserNotFound. Constraint violations
	// surface as the Err*Conflict sentinels.
	LinkAccount(ctx context.Context, account *Account) error

	// DeletePendingUser removes a registration that was never verified or used,
	// or returns ErrUserNotFound when the user is not one.
	DeletePendingUser(ctx context.Context, userID int64) error

	// GetUserByEmail finds a local account that already owns the address.
	// It returns ErrUserNotFound when no row matches.
	GetUserByEmail(ctx context.Context, email string) (*auth.User, error)

	// GetUserByID re-reads the user when a one-time code is exchanged, so the
	// token reflects the account's current state.
	GetUserByID(ctx context.Context, id int64) (*auth.User, error)

	// CreateUserWithAccount inserts the user and its external identity in one
	// transaction. Constraint violations surface as the Err*Conflict sentinels.
	CreateUserWithAccount(ctx context.Context, user *auth.User, account *Account) error
}

// GoogleProvider is the external dependency. Keeping it an interface keeps the
// service tests free of network calls and of go-oidc.
type GoogleProvider interface {
	// AuthURL builds the Google authorization URL for state + PKCE challenge.
	AuthURL(state, codeChallenge string) string

	// Exchange swaps the authorization code + PKCE verifier for a Google ID
	// token, verifies it, and returns only the claims this service trusts.
	Exchange(ctx context.Context, code, codeVerifier string) (*GoogleClaims, error)
}

// GoogleClaims is the verified subset of the ID token. It is deliberately not
// a token: nothing here can be replayed against Google.
type GoogleClaims struct {
	Subject       string
	Email         string
	EmailVerified bool
	// HostedDomain is the "hd" claim, set for Google Workspace accounts.
	HostedDomain string
}

// SessionIssuer is implemented by *auth.Service. It is the seam that lets the
// OAuth flow mint exactly the same JWT + refresh token pair as /login instead of
// duplicating token policy.
type SessionIssuer interface {
	IssueSession(ctx context.Context, user *auth.User, userAgent, ipAddress string) (*auth.Result, error)
}

// LoginCodeStore holds short-lived, single-use codes that the callback hands to
// the SPA. It stores only the user ID: tokens are minted at exchange time, so a
// store entry is never itself a credential.
type LoginCodeStore interface {
	// Put stores userID under a fresh random code.
	Put(ctx context.Context, userID int64) (code string, err error)

	// Take consumes a code, returning the user ID exactly once.
	Take(ctx context.Context, code string) (userID int64, ok bool)
}
