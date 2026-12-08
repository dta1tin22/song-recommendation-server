// Package emailverify proves that a registered account owns its email address:
// a link is mailed, and opening it plus re-entering the password marks the
// address verified.
//
// The password is required so that someone who registers with another person's
// address cannot get an account activated by that person clicking the link.
package emailverify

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
	// TokenTTL is how long a verification link stays usable.
	TokenTTL = 24 * time.Hour

	tokenBytes  = 32
	maxTokenLen = 256

	sendTimeout = 15 * time.Second

	// verifyPath is the frontend route that asks for the password.
	verifyPath = "/verify-email"
)

// Compile-time proof that auth can hand new registrations to this service.
var _ auth.VerificationSender = (*Service)(nil)

type Service struct {
	repo     Repository
	mailer   mail.Mailer
	frontend string

	inflight sync.WaitGroup
}

// NewService builds the service. frontendURL comes from configuration, never
// from request data.
func NewService(repo Repository, mailer mail.Mailer, frontendURL string) *Service {
	return &Service{
		repo:     repo,
		mailer:   mailer,
		frontend: strings.TrimRight(frontendURL, "/"),
	}
}

// SendVerification issues a fresh link for the account and mails it in the
// background.
func (s *Service) SendVerification(ctx context.Context, userID int64, email string) error {
	buf := make([]byte, tokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Errorf("generate verification token: %w", err)
	}
	raw := base64.RawURLEncoding.EncodeToString(buf)

	if err := s.repo.ReplaceToken(ctx, userID, secret.Hash(raw), TokenTTL); err != nil {
		return err
	}

	s.deliver(email, s.frontend+verifyPath+"?token="+url.QueryEscape(raw))
	return nil
}

// Resend mails a new link to an unverified account. It returns nil whether or
// not such an account exists, so it cannot be used to discover accounts.
func (s *Service) Resend(ctx context.Context, identifier string) error {
	identifier = NormalizeIdentifier(identifier)
	if identifier == "" {
		return fmt.Errorf("%w: username or email is required", auth.ErrInvalidInput)
	}

	user, err := s.repo.FindUserByIdentifier(ctx, identifier)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return nil
		}
		return err
	}
	if !user.IsActive || user.EmailVerified || user.PasswordHash == "" {
		return nil
	}

	return s.SendVerification(ctx, user.ID, user.Email)
}

// Verify marks the email behind token as verified. A wrong password is
// auth.ErrInvalidCredentials and leaves the link usable.
func (s *Service) Verify(ctx context.Context, token, password string) error {
	token = strings.TrimSpace(token)
	if password == "" {
		return fmt.Errorf("%w: password is required", auth.ErrInvalidInput)
	}
	if token == "" || len(token) > maxTokenLen {
		return ErrInvalidToken
	}
	hash := secret.Hash(token)

	user, err := s.repo.FindUserByToken(ctx, hash)
	if err != nil {
		if errors.Is(err, ErrTokenNotFound) {
			return ErrInvalidToken
		}
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)) != nil {
		return auth.ErrInvalidCredentials
	}

	if err := s.repo.MarkVerified(ctx, hash, user.PasswordHash); err != nil {
		if errors.Is(err, ErrTokenNotFound) {
			return ErrInvalidToken
		}
		return err
	}
	return nil
}

// Wait blocks until every email handed to deliver has finished.
func (s *Service) Wait() {
	s.inflight.Wait()
}

// deliver sends without tying the mail to the request, whose context ends with
// the response.
func (s *Service) deliver(to, link string) {
	s.inflight.Add(1)
	go func() {
		defer s.inflight.Done()

		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		defer cancel()

		// The error never contains the link or the address (mail's contract).
		if err := s.mailer.SendEmailVerification(ctx, to, link); err != nil {
			log.Printf("emailverify: send verification email failed: %v", err)
		}
	}()
}

// NormalizeIdentifier lower-cases and trims, matching how registration stores
// usernames and emails.
func NormalizeIdentifier(identifier string) string {
	return strings.ToLower(strings.TrimSpace(identifier))
}
