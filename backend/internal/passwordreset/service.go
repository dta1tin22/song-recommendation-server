// Package passwordreset implements "forgot password": the user asks for a link
// by email, opens it, and chooses a new password.
//
// The raw token exists in exactly two places: the email and the link the user
// opens. The database stores only its SHA-256 digest.
package passwordreset

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/mail"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/secret"

	"golang.org/x/crypto/bcrypt"
)

const (
	// resetTokenBytes is the entropy of a reset token: 256 bits, so a fast hash
	// is sufficient for storage (same reasoning as refresh tokens).
	resetTokenBytes = 32

	// maxTokenLen bounds what is hashed. A real token is 43 characters; anything
	// much longer cannot be one and is rejected before any work is done.
	maxTokenLen = 256

	// sendTimeout bounds one background delivery attempt.
	sendTimeout = 15 * time.Second

	// resetPath is the frontend route that renders the new-password form.
	resetPath = "/reset-password"
)

type Service struct {
	repo       Repository
	mailer     mail.Mailer
	frontend   string
	tokenTTL   time.Duration
	bcryptCost int

	// inflight tracks mails still being delivered, so shutdown can wait for them.
	inflight sync.WaitGroup
}

// NewService builds the service. frontendURL is the trusted FRONTEND_URL from
// configuration (no trailing slash): the link is never built from request data,
// so a forged Host header cannot point a reset link at another site.
func NewService(repo Repository, mailer mail.Mailer, frontendURL string, tokenTTL time.Duration, bcryptCost int) *Service {
	return &Service{
		repo:       repo,
		mailer:     mailer,
		frontend:   strings.TrimRight(frontendURL, "/"),
		tokenTTL:   tokenTTL,
		bcryptCost: bcryptCost,
	}
}

// RequestReset starts a reset for the account that owns email.
//
// It returns nil whether or not the address is registered, so the endpoint
// cannot be used to discover which emails have accounts. Only a malformed
// address (ErrInvalidInput) or a storage failure is reported.
//
// An email is sent for every active account, including a Google account without
// a local password: for it the link sets the first one, since the mailbox proves
// ownership.
//
// The email itself is delivered in the background: its latency (or failure)
// must not change the response, which would reveal whether the account exists.
func (s *Service) RequestReset(ctx context.Context, email string) error {
	email = NormalizeEmail(email)
	if err := auth.ValidateEmail(email); err != nil {
		return err
	}

	user, err := s.repo.FindUserByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil
		}
		return err
	}
	if !user.IsActive {
		return nil
	}

	raw, hash, err := generateToken()
	if err != nil {
		return err
	}

	if err := s.repo.ReplaceToken(ctx, user.ID, hash, s.tokenTTL); err != nil {
		return err
	}

	s.deliver(user.Email, s.resetLink(raw))
	return nil
}

// ResetPassword spends the token and sets the new password. Every failure to use
// the token (unknown, used, expired, deactivated account) is ErrInvalidResetToken.
//
// The password is validated and hashed before the token is looked at, so a weak
// password does not burn the link and an invalid token costs the same bcrypt
// work as a valid one.
func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) error {
	token = strings.TrimSpace(token)

	if err := auth.ValidatePassword(newPassword); err != nil {
		return err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), s.bcryptCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	if token == "" || len(token) > maxTokenLen {
		return ErrInvalidResetToken
	}

	if err := s.repo.ResetPassword(ctx, secret.Hash(token), string(hash)); err != nil {
		if errors.Is(err, ErrTokenNotFound) {
			return ErrInvalidResetToken
		}
		return err
	}

	return nil
}

// Wait blocks until every email handed to deliver has finished. Call it during
// graceful shutdown, after the HTTP server has stopped accepting requests.
func (s *Service) Wait() {
	s.inflight.Wait()
}

// deliver sends the email without tying it to the request: the request context
// ends as soon as the response is written, which would cancel the send.
func (s *Service) deliver(to, link string) {
	s.inflight.Add(1)
	go func() {
		defer s.inflight.Done()

		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		defer cancel()

		// The error never contains the link or the address (mail's contract), so
		// it is safe to log. A failure is not surfaced to the caller on purpose.
		if err := s.mailer.SendPasswordReset(ctx, to, link); err != nil {
			log.Printf("passwordreset: send reset email failed: %v", err)
		}
	}()
}

func (s *Service) resetLink(rawToken string) string {
	return s.frontend + resetPath + "?token=" + url.QueryEscape(rawToken)
}

// NormalizeEmail lower-cases and trims an address, matching how registration
// stores users.email.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// generateToken returns a reset token as two forms: raw goes into the email and
// is never stored; hash (SHA-256 hex, 64 chars) is what the database keeps.
func generateToken() (raw, hash string, err error) {
	buf := make([]byte, resetTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate reset token: %w", err)
	}

	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, secret.Hash(raw), nil
}
