package oauth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
)

// maxUsernameAttempts bounds retries after users_username_key collisions.
// Each retry generates a new random suffix, so exhausting three is already
// implausible; the bound exists so a pathological collision cannot loop.
const maxUsernameAttempts = 3

// LoginInput is everything the callback has after Google redirects back.
type LoginInput struct {
	Code         string
	CodeVerifier string
	UserAgent    string
	IPAddress    string
}

// ExchangeInput describes the SPA's claim of a one-time code. The audit fields
// are recorded on the refresh token minted at exchange time.
type ExchangeInput struct {
	Code      string
	UserAgent string
	IPAddress string
}

// Service is the OAuth domain. It owns the decision tree and delegates token
// minting to auth, persistence to Repository and Google to GoogleProvider.
type Service struct {
	repo     Repository
	provider GoogleProvider
	sessions SessionIssuer
	codes    LoginCodeStore
}

func NewService(repo Repository, provider GoogleProvider, sessions SessionIssuer, codes LoginCodeStore) *Service {
	return &Service{
		repo:     repo,
		provider: provider,
		sessions: sessions,
		codes:    codes,
	}
}

// AuthURL delegates to the provider; the handler must not talk to Google
// directly.
func (s *Service) AuthURL(state, codeChallenge string) string {
	return s.provider.AuthURL(state, codeChallenge)
}

// LoginWithGoogle verifies the Google identity and returns the local user. It
// deliberately mints no tokens: the callback only stores a one-time code, and
// /exchange calls IssueSession. That keeps the code store free of credentials
// and avoids session rows for abandoned logins.
func (s *Service) LoginWithGoogle(ctx context.Context, in LoginInput) (*auth.User, error) {
	claims, err := s.provider.Exchange(ctx, in.Code, in.CodeVerifier)
	if err != nil {
		return nil, err
	}

	// Google is the authority on email ownership; an unverified address must
	// never be used to look up or create a local account.
	if !claims.EmailVerified {
		return nil, ErrEmailNotVerified
	}

	providerUserID := strings.TrimSpace(claims.Subject)
	email := normalizeEmail(claims.Email)
	if providerUserID == "" || email == "" {
		return nil, fmt.Errorf("%w: missing sub or email claim", ErrInvalidIDToken)
	}

	// Identity is the ID token's sub, never the email: the email can change and
	// a local /register does not prove ownership of it.
	user, err := s.repo.GetUserByProvider(ctx, ProviderGoogle, providerUserID)
	switch {
	case err == nil:
		return activeUser(user)
	case errors.Is(err, ErrAccountNotFound):
		// First Google sign-in for this sub.
	default:
		return nil, err
	}

	// A local account already owns this email. Reject instead of linking: the
	// password account never proved it owns the address.
	if _, err := s.repo.GetUserByEmail(ctx, email); err == nil {
		return nil, ErrAccountConflict
	} else if !errors.Is(err, ErrUserNotFound) {
		return nil, err
	}

	return s.createUser(ctx, email, providerUserID)
}

// createUser inserts the local user and its Google identity in one
// transaction, retrying only username collisions.
func (s *Service) createUser(ctx context.Context, email, providerUserID string) (*auth.User, error) {
	for attempt := 0; attempt < maxUsernameAttempts; attempt++ {
		user := &auth.User{
			Username: generateUsername(email, attempt),
			Email:    email,
			// PasswordHash stays empty; the repository writes NULL.
			Role:          "user", // hardcoded: never taken from Google
			IsActive:      true,
			EmailVerified: true, // Google already verified it
		}
		account := &Account{
			Provider:       ProviderGoogle,
			ProviderUserID: providerUserID,
			Email:          email,
		}

		err := s.repo.CreateUserWithAccount(ctx, user, account)
		switch {
		case err == nil:
			return user, nil

		case errors.Is(err, ErrUsernameConflict):
			// Try again with a new random suffix.
			continue

		case errors.Is(err, ErrEmailConflict):
			// A concurrent /register claimed the email between our lookup and
			// this insert. The policy is still "reject, never auto-link".
			return nil, ErrAccountConflict

		case errors.Is(err, ErrProviderAccountConflict), errors.Is(err, ErrUserAccountConflict):
			// Another request completed the same Google sign-in concurrently.
			// Re-read the link and continue as that user.
			existing, lookupErr := s.repo.GetUserByProvider(ctx, ProviderGoogle, providerUserID)
			if lookupErr != nil {
				if errors.Is(lookupErr, ErrAccountNotFound) {
					return nil, ErrAccountConflict
				}
				return nil, lookupErr
			}
			return activeUser(existing)

		default:
			return nil, err
		}
	}

	return nil, fmt.Errorf("create oauth user: username collisions exhausted for %q", email)
}

// IssueLoginCode stores the user behind a fresh single-use code. Only the user
// ID is persisted, never a token.
func (s *Service) IssueLoginCode(ctx context.Context, userID int64) (string, error) {
	return s.codes.Put(ctx, userID)
}

// ExchangeLoginCode consumes the code, re-reads the user (state may have
// changed since the callback) and mints the session. This is the only place the
// OAuth flow calls IssueSession.
func (s *Service) ExchangeLoginCode(ctx context.Context, in ExchangeInput) (*auth.Result, error) {
	userID, ok := s.codes.Take(ctx, strings.TrimSpace(in.Code))
	if !ok {
		return nil, ErrInvalidLoginCode
	}

	user, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			// The account was deleted during the one-minute window.
			return nil, ErrInvalidLoginCode
		}
		return nil, err
	}

	if !user.IsActive {
		return nil, ErrAccountDisabled
	}

	return s.sessions.IssueSession(ctx, user, in.UserAgent, in.IPAddress)
}

// activeUser rejects a matched account that has been deactivated.
func activeUser(user *auth.User) (*auth.User, error) {
	if !user.IsActive {
		return nil, ErrAccountDisabled
	}
	return user, nil
}

// normalizeEmail mirrors auth.Register: local accounts store lower-case
// addresses, so the conflict check must compare in the same form.
func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
