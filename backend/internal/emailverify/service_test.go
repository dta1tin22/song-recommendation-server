package emailverify

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/secret"

	"golang.org/x/crypto/bcrypt"
)

type fakeRepo struct {
	user      *auth.User
	tokenHash string
	ttl       time.Duration
}

func (f *fakeRepo) FindUserByIdentifier(_ context.Context, identifier string) (*auth.User, error) {
	if f.user == nil || (f.user.Email != identifier && f.user.Username != identifier) {
		return nil, ErrUserNotFound
	}
	return f.user, nil
}

func (f *fakeRepo) ReplaceToken(_ context.Context, _ int64, tokenHash string, ttl time.Duration) error {
	f.tokenHash, f.ttl = tokenHash, ttl
	return nil
}

func (f *fakeRepo) FindUserByToken(_ context.Context, tokenHash string) (*auth.User, error) {
	if f.tokenHash == "" || tokenHash != f.tokenHash {
		return nil, ErrTokenNotFound
	}
	return f.user, nil
}

func (f *fakeRepo) MarkVerified(_ context.Context, tokenHash, passwordHash string) error {
	if tokenHash != f.tokenHash || passwordHash != f.user.PasswordHash {
		return ErrTokenNotFound
	}
	f.user.EmailVerified = true
	f.tokenHash = ""
	return nil
}

type fakeMailer struct{ to, link string }

func (f *fakeMailer) SendPasswordReset(context.Context, string, string) error { return nil }

func (f *fakeMailer) SendEmailVerification(_ context.Context, to, link string) error {
	f.to, f.link = to, link
	return nil
}

func newFixture(t *testing.T) (*Service, *fakeRepo, *fakeMailer) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("correct-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	repo := &fakeRepo{user: &auth.User{
		ID: 7, Username: "alice", Email: "alice@example.com", PasswordHash: string(hash), IsActive: true,
	}}
	mailer := &fakeMailer{}
	return NewService(repo, mailer, "http://localhost:5173/"), repo, mailer
}

func sentToken(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(link, "http://localhost:5173/verify-email?") {
		t.Fatalf("link = %q", link)
	}
	return u.Query().Get("token")
}

func TestSendThenVerify(t *testing.T) {
	svc, repo, mailer := newFixture(t)
	ctx := context.Background()

	if err := svc.Resend(ctx, " Alice "); err != nil {
		t.Fatalf("Resend: %v", err)
	}
	svc.Wait()
	token := sentToken(t, mailer.link)

	if mailer.to != "alice@example.com" {
		t.Errorf("to = %q", mailer.to)
	}
	if repo.tokenHash != secret.Hash(token) {
		t.Error("the stored value is not the hash of the mailed token")
	}
	if repo.ttl != TokenTTL {
		t.Errorf("ttl = %s", repo.ttl)
	}

	if err := svc.Verify(ctx, token, "wrong-password"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("wrong password: error = %v", err)
	}
	if repo.user.EmailVerified {
		t.Fatal("verified with a wrong password")
	}

	// The link survived the wrong password.
	if err := svc.Verify(ctx, token, "correct-password"); err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !repo.user.EmailVerified {
		t.Fatal("email not marked verified")
	}

	if err := svc.Verify(ctx, token, "correct-password"); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("reused link: error = %v", err)
	}
}

func TestResendSendsNothingWhenThereIsNothingToVerify(t *testing.T) {
	tests := map[string]func(*auth.User){
		"already verified": func(u *auth.User) { u.EmailVerified = true },
		"deactivated":      func(u *auth.User) { u.IsActive = false },
		"google only":      func(u *auth.User) { u.PasswordHash = "" },
		"unknown":          func(u *auth.User) { u.Email, u.Username = "bob@example.com", "bob" },
	}

	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			svc, repo, mailer := newFixture(t)
			mutate(repo.user)

			if err := svc.Resend(context.Background(), "alice@example.com"); err != nil {
				t.Fatalf("Resend: %v", err)
			}
			svc.Wait()
			if mailer.link != "" || repo.tokenHash != "" {
				t.Error("a link was issued")
			}
		})
	}
}

func TestVerifyRejectsUnusableInput(t *testing.T) {
	svc, _, _ := newFixture(t)
	ctx := context.Background()

	for _, token := range []string{"", "unknown", strings.Repeat("a", maxTokenLen+1)} {
		if err := svc.Verify(ctx, token, "correct-password"); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("token of length %d: error = %v", len(token), err)
		}
	}
	if err := svc.Verify(ctx, "unknown", ""); !errors.Is(err, auth.ErrInvalidInput) {
		t.Errorf("empty password: error = %v", err)
	}
}
