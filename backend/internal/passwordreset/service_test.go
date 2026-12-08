package passwordreset

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/secret"

	"golang.org/x/crypto/bcrypt"
)

const (
	testFrontend = "http://localhost:5173"
	testTTL      = 30 * time.Minute
	testCost     = bcrypt.MinCost
	oldPassword  = "old-password-1"
	newPassword  = "new-password-1"
)

// fakeRepo is an in-memory Repository that mimics the real contract: tokens are
// keyed by hash, a new token retires the old ones, and a reset spends the token,
// changes the password, clears the lock and ends every session.
type fakeRepo struct {
	mu     sync.Mutex
	now    time.Time
	users  map[string]*auth.User // by email
	tokens map[string]*fakeToken // by hash
	// sessions counts refresh tokens per user; ResetPassword zeroes it.
	sessions map[int64]int
	// findErr / replaceErr / resetErr inject storage failures.
	findErr, replaceErr, resetErr error
}

type fakeToken struct {
	userID    int64
	expiresAt time.Time
	used      bool
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		now:      time.Now(),
		users:    map[string]*auth.User{},
		tokens:   map[string]*fakeToken{},
		sessions: map[int64]int{},
	}
}

func (f *fakeRepo) addUser(u *auth.User) *auth.User {
	f.users[u.Email] = u
	f.sessions[u.ID] = 2
	return u
}

func (f *fakeRepo) FindUserByEmail(_ context.Context, email string) (*auth.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.findErr != nil {
		return nil, f.findErr
	}
	u, ok := f.users[email]
	if !ok {
		return nil, ErrUserNotFound
	}
	return u, nil
}

func (f *fakeRepo) ReplaceToken(_ context.Context, userID int64, hash string, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.replaceErr != nil {
		return f.replaceErr
	}
	for _, tok := range f.tokens {
		if tok.userID == userID {
			tok.used = true
		}
	}
	f.tokens[hash] = &fakeToken{userID: userID, expiresAt: f.now.Add(ttl)}
	return nil
}

func (f *fakeRepo) ResetPassword(_ context.Context, hash, passwordHash string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.resetErr != nil {
		return f.resetErr
	}
	tok, ok := f.tokens[hash]
	if !ok || tok.used || !f.now.Before(tok.expiresAt) {
		return ErrTokenNotFound
	}

	var user *auth.User
	for _, u := range f.users {
		if u.ID == tok.userID {
			user = u
		}
	}
	if user == nil || !user.IsActive {
		return ErrTokenNotFound
	}

	user.PasswordHash = passwordHash
	user.FailedLogins = 0
	user.LockedUntil = nil
	f.sessions[user.ID] = 0
	for _, t := range f.tokens {
		if t.userID == user.ID {
			t.used = true
		}
	}
	return nil
}

// fakeMailer records every message instead of sending it.
type fakeMailer struct {
	mu   sync.Mutex
	sent []sentMail
	err  error
}

type sentMail struct{ to, link string }

func (m *fakeMailer) SendPasswordReset(_ context.Context, to, link string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.sent = append(m.sent, sentMail{to: to, link: link})
	return m.err
}

func newTestService(t *testing.T) (*Service, *fakeRepo, *fakeMailer) {
	t.Helper()

	repo := newFakeRepo()
	mailer := &fakeMailer{}
	return NewService(repo, mailer, testFrontend+"/", testTTL, testCost), repo, mailer
}

func passwordUser(t *testing.T, repo *fakeRepo) *auth.User {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte(oldPassword), testCost)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	locked := time.Now().Add(time.Hour)
	return repo.addUser(&auth.User{
		ID: 7, Username: "alice", Email: "alice@example.com",
		PasswordHash: string(hash), Role: "user", IsActive: true,
		FailedLogins: 3, LockedUntil: &locked,
	})
}

// tokenFromLink extracts the raw token the way the browser page will.
func tokenFromLink(t *testing.T, link string) string {
	t.Helper()

	u, err := url.Parse(link)
	if err != nil {
		t.Fatalf("parse link %q: %v", link, err)
	}
	token := u.Query().Get("token")
	if token == "" {
		t.Fatalf("link %q has no token", link)
	}
	return token
}

// requestLink drives RequestReset and returns the link that was mailed.
func requestLink(t *testing.T, s *Service, mailer *fakeMailer, email string) string {
	t.Helper()

	if err := s.RequestReset(context.Background(), email); err != nil {
		t.Fatalf("RequestReset: %v", err)
	}
	s.Wait()

	mailer.mu.Lock()
	defer mailer.mu.Unlock()
	if len(mailer.sent) == 0 {
		t.Fatal("no email was sent")
	}
	return mailer.sent[len(mailer.sent)-1].link
}

func TestRequestResetSendsLinkAndStoresOnlyHash(t *testing.T) {
	s, repo, mailer := newTestService(t)
	passwordUser(t, repo)

	link := requestLink(t, s, mailer, "  Alice@Example.com ")

	if len(mailer.sent) != 1 || mailer.sent[0].to != "alice@example.com" {
		t.Fatalf("sent = %+v, want one mail to the normalised address", mailer.sent)
	}
	if !strings.HasPrefix(link, testFrontend+"/reset-password?token=") {
		t.Errorf("link = %q, want the configured frontend origin and path (single slash)", link)
	}

	raw := tokenFromLink(t, link)
	if _, ok := repo.tokens[raw]; ok {
		t.Error("the raw token was stored; only its hash may be")
	}
	if _, ok := repo.tokens[secret.Hash(raw)]; !ok {
		t.Error("the hash of the mailed token is not stored")
	}
}

func TestRequestResetIsSilentForUnknownAndIneligibleAccounts(t *testing.T) {
	s, repo, mailer := newTestService(t)

	repo.addUser(&auth.User{ID: 2, Email: "off@example.com", PasswordHash: "x", IsActive: false})

	for _, email := range []string{"nobody@example.com", "off@example.com"} {
		if err := s.RequestReset(context.Background(), email); err != nil {
			t.Errorf("%s: RequestReset returned %v, want nil (no account enumeration)", email, err)
		}
	}
	s.Wait()

	if len(mailer.sent) != 0 {
		t.Errorf("sent = %+v, want no mail", mailer.sent)
	}
	if len(repo.tokens) != 0 {
		t.Errorf("tokens = %d, want none stored", len(repo.tokens))
	}
}

func TestRequestResetLetsGoogleAccountSetItsFirstPassword(t *testing.T) {
	s, repo, mailer := newTestService(t)
	repo.addUser(&auth.User{ID: 1, Email: "google@example.com", IsActive: true, EmailVerified: true})

	token := tokenFromLink(t, requestLink(t, s, mailer, "google@example.com"))

	if err := s.ResetPassword(context.Background(), token, "a-first-password"); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}
}

func TestRequestResetRejectsMalformedEmail(t *testing.T) {
	s, _, mailer := newTestService(t)

	for _, email := range []string{"", "   ", "not-an-email", "a@", "@b.com"} {
		err := s.RequestReset(context.Background(), email)
		if !errors.Is(err, auth.ErrInvalidInput) {
			t.Errorf("%q: error = %v, want ErrInvalidInput", email, err)
		}
	}
	s.Wait()
	if len(mailer.sent) != 0 {
		t.Error("a mail was sent for a malformed address")
	}
}

func TestRequestResetNewLinkRetiresTheOldOne(t *testing.T) {
	s, repo, mailer := newTestService(t)
	passwordUser(t, repo)

	first := tokenFromLink(t, requestLink(t, s, mailer, "alice@example.com"))
	second := tokenFromLink(t, requestLink(t, s, mailer, "alice@example.com"))

	if err := s.ResetPassword(context.Background(), first, newPassword); !errors.Is(err, ErrInvalidResetToken) {
		t.Errorf("old link: error = %v, want ErrInvalidResetToken", err)
	}
	if err := s.ResetPassword(context.Background(), second, newPassword); err != nil {
		t.Errorf("newest link: error = %v, want success", err)
	}
}

func TestRequestResetSurvivesMailerFailure(t *testing.T) {
	s, repo, mailer := newTestService(t)
	passwordUser(t, repo)
	mailer.err = errors.New("provider down")

	if err := s.RequestReset(context.Background(), "alice@example.com"); err != nil {
		t.Errorf("RequestReset returned %v, want nil: delivery failure must not change the answer", err)
	}
	s.Wait()
}

func TestRequestResetReportsStorageFailures(t *testing.T) {
	s, repo, mailer := newTestService(t)
	passwordUser(t, repo)

	repo.findErr = errors.New("db down")
	if err := s.RequestReset(context.Background(), "alice@example.com"); err == nil {
		t.Error("lookup failure was swallowed")
	}

	repo.findErr = nil
	repo.replaceErr = errors.New("db down")
	if err := s.RequestReset(context.Background(), "alice@example.com"); err == nil {
		t.Error("token storage failure was swallowed")
	}
	s.Wait()

	if len(mailer.sent) != 0 {
		t.Error("a link was mailed although it could not be stored")
	}
}

func TestResetPasswordChangesHashClearsLockAndEndsSessions(t *testing.T) {
	s, repo, mailer := newTestService(t)
	user := passwordUser(t, repo)

	token := tokenFromLink(t, requestLink(t, s, mailer, "alice@example.com"))
	if err := s.ResetPassword(context.Background(), token, newPassword); err != nil {
		t.Fatalf("ResetPassword: %v", err)
	}

	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(newPassword)) != nil {
		t.Error("the new password does not match the stored hash")
	}
	if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(oldPassword)) == nil {
		t.Error("the old password still matches")
	}
	if user.FailedLogins != 0 || user.LockedUntil != nil {
		t.Errorf("lockout not cleared: failed=%d lockedUntil=%v", user.FailedLogins, user.LockedUntil)
	}
	if repo.sessions[user.ID] != 0 {
		t.Errorf("sessions = %d, want every refresh token deleted", repo.sessions[user.ID])
	}
}

func TestResetPasswordTokenIsSingleUse(t *testing.T) {
	s, repo, mailer := newTestService(t)
	passwordUser(t, repo)

	token := tokenFromLink(t, requestLink(t, s, mailer, "alice@example.com"))
	if err := s.ResetPassword(context.Background(), token, newPassword); err != nil {
		t.Fatalf("first use: %v", err)
	}
	if err := s.ResetPassword(context.Background(), token, "another-password-1"); !errors.Is(err, ErrInvalidResetToken) {
		t.Errorf("second use: error = %v, want ErrInvalidResetToken", err)
	}
}

func TestResetPasswordRejectsExpiredAndUnknownTokens(t *testing.T) {
	s, repo, mailer := newTestService(t)
	passwordUser(t, repo)

	token := tokenFromLink(t, requestLink(t, s, mailer, "alice@example.com"))

	repo.now = repo.now.Add(testTTL) // exactly at expiry: no longer valid
	if err := s.ResetPassword(context.Background(), token, newPassword); !errors.Is(err, ErrInvalidResetToken) {
		t.Errorf("expired: error = %v, want ErrInvalidResetToken", err)
	}

	for _, bad := range []string{"", "   ", "does-not-exist", strings.Repeat("a", maxTokenLen+1)} {
		if err := s.ResetPassword(context.Background(), bad, newPassword); !errors.Is(err, ErrInvalidResetToken) {
			t.Errorf("token %q: error = %v, want ErrInvalidResetToken", bad, err)
		}
	}
}

func TestResetPasswordWeakPasswordDoesNotBurnTheLink(t *testing.T) {
	s, repo, mailer := newTestService(t)
	passwordUser(t, repo)

	token := tokenFromLink(t, requestLink(t, s, mailer, "alice@example.com"))

	for _, weak := range []string{"", "short", strings.Repeat("x", 73)} {
		if err := s.ResetPassword(context.Background(), token, weak); !errors.Is(err, auth.ErrInvalidInput) {
			t.Errorf("password %q: error = %v, want ErrInvalidInput", weak, err)
		}
	}

	if err := s.ResetPassword(context.Background(), token, newPassword); err != nil {
		t.Errorf("link was spent by rejected attempts: %v", err)
	}
}

func TestResetPasswordRefusesDeactivatedAccount(t *testing.T) {
	s, repo, mailer := newTestService(t)
	user := passwordUser(t, repo)

	token := tokenFromLink(t, requestLink(t, s, mailer, "alice@example.com"))
	user.IsActive = false

	if err := s.ResetPassword(context.Background(), token, newPassword); !errors.Is(err, ErrInvalidResetToken) {
		t.Errorf("error = %v, want ErrInvalidResetToken for a deactivated account", err)
	}
}

func TestResetPasswordReportsStorageFailure(t *testing.T) {
	s, repo, mailer := newTestService(t)
	passwordUser(t, repo)

	token := tokenFromLink(t, requestLink(t, s, mailer, "alice@example.com"))
	repo.resetErr = errors.New("db down")

	err := s.ResetPassword(context.Background(), token, newPassword)
	if err == nil || errors.Is(err, ErrInvalidResetToken) {
		t.Errorf("error = %v, want the storage error, not an invalid-token answer", err)
	}
}

func (m *fakeMailer) SendEmailVerification(context.Context, string, string) error { return nil }
