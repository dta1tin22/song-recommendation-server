package oauth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
)

// Compile-time proof that the real auth service satisfies the seam oauth uses
// for token minting.
var _ SessionIssuer = (*auth.Service)(nil)

// --- fakes -----------------------------------------------------------------

type fakeRepo struct {
	byProvider map[string]*auth.User
	byEmail    map[string]*auth.User
	byID       map[int64]*auth.User

	getProviderErr error
	getEmailErr    error
	getIDErr       error

	// createErrs is consumed one per CreateUserWithAccount call, so a test can
	// script collisions and races.
	createErrs []error
	// onCreateErr runs just before a scripted create error is returned, letting
	// a test simulate the row another request inserted.
	onCreateErr func()

	linkErr error
	linked  []*Account
	deleted []int64

	createCalls     int
	createdUsers    []*auth.User
	createdAccounts []*Account
	nextID          int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		byProvider: map[string]*auth.User{},
		byEmail:    map[string]*auth.User{},
		byID:       map[int64]*auth.User{},
		nextID:     1,
	}
}

func providerKey(provider, sub string) string { return provider + "|" + sub }

func (f *fakeRepo) GetUserByProvider(_ context.Context, provider, sub string) (*auth.User, error) {
	if f.getProviderErr != nil {
		return nil, f.getProviderErr
	}
	if user, ok := f.byProvider[providerKey(provider, sub)]; ok {
		return user, nil
	}
	return nil, ErrAccountNotFound
}

func (f *fakeRepo) LinkAccount(_ context.Context, account *Account) error {
	if f.linkErr != nil {
		return f.linkErr
	}
	f.linked = append(f.linked, account)
	return nil
}

func (f *fakeRepo) DeletePendingUser(_ context.Context, id int64) error {
	f.deleted = append(f.deleted, id)
	for email, user := range f.byEmail {
		if user.ID == id {
			delete(f.byEmail, email)
		}
	}
	return nil
}

func (f *fakeRepo) GetUserByEmail(_ context.Context, email string) (*auth.User, error) {
	if f.getEmailErr != nil {
		return nil, f.getEmailErr
	}
	if user, ok := f.byEmail[email]; ok {
		return user, nil
	}
	return nil, ErrUserNotFound
}

func (f *fakeRepo) GetUserByID(_ context.Context, id int64) (*auth.User, error) {
	if f.getIDErr != nil {
		return nil, f.getIDErr
	}
	if user, ok := f.byID[id]; ok {
		return user, nil
	}
	return nil, ErrUserNotFound
}

func (f *fakeRepo) CreateUserWithAccount(_ context.Context, user *auth.User, account *Account) error {
	f.createCalls++
	f.createdUsers = append(f.createdUsers, user)
	f.createdAccounts = append(f.createdAccounts, account)

	if len(f.createErrs) > 0 {
		err := f.createErrs[0]
		f.createErrs = f.createErrs[1:]
		if f.onCreateErr != nil {
			f.onCreateErr()
		}
		if err != nil {
			return err
		}
	}

	user.ID = f.nextID
	f.nextID++

	f.byProvider[providerKey(account.Provider, account.ProviderUserID)] = user
	f.byEmail[user.Email] = user
	f.byID[user.ID] = user
	return nil
}

type fakeProvider struct {
	claims *GoogleClaims
	err    error

	gotCode     string
	gotVerifier string
}

func (f *fakeProvider) AuthURL(state, challenge string) string {
	return "https://accounts.google.com/auth?state=" + state + "&code_challenge=" + challenge
}

func (f *fakeProvider) Exchange(_ context.Context, code, verifier string) (*GoogleClaims, error) {
	f.gotCode = code
	f.gotVerifier = verifier
	return f.claims, f.err
}

type fakeSessions struct {
	calls int
	user  *auth.User
	ua    string
	ip    string
	err   error
}

func (f *fakeSessions) IssueSession(_ context.Context, user *auth.User, ua, ip string) (*auth.Result, error) {
	f.calls++
	f.user = user
	f.ua = ua
	f.ip = ip
	if f.err != nil {
		return nil, f.err
	}
	return &auth.Result{Token: "access-token", RefreshToken: "refresh-token", User: user}, nil
}

func newTestService() (*Service, *fakeRepo, *fakeProvider, *fakeSessions, *MemoryLoginCodeStore) {
	repo := newFakeRepo()
	provider := &fakeProvider{}
	sessions := &fakeSessions{}
	store := NewMemoryLoginCodeStore(LoginCodeTTL)
	return NewService(repo, provider, sessions, store), repo, provider, sessions, store
}

func verifiedClaims(sub, email string) *GoogleClaims {
	return &GoogleClaims{Subject: sub, Email: email, EmailVerified: true}
}

func loginInput() LoginInput {
	return LoginInput{Code: "auth-code", CodeVerifier: "verifier", UserAgent: "ua", IPAddress: "203.0.113.7"}
}

// --- LoginWithGoogle -------------------------------------------------------

func TestLoginWithGoogleRejectsUnverifiedEmail(t *testing.T) {
	svc, _, provider, sessions, _ := newTestService()
	provider.claims = &GoogleClaims{Subject: "sub-1", Email: "alice@example.com", EmailVerified: false}

	_, err := svc.LoginWithGoogle(context.Background(), loginInput())
	if !errors.Is(err, ErrEmailNotVerified) {
		t.Fatalf("error = %v, want ErrEmailNotVerified", err)
	}
	if provider.gotCode != "auth-code" || provider.gotVerifier != "verifier" {
		t.Errorf("Exchange got code=%q verifier=%q", provider.gotCode, provider.gotVerifier)
	}
	if sessions.calls != 0 {
		t.Errorf("IssueSession called %d times, want 0", sessions.calls)
	}
}

func TestLoginWithGoogleRejectsMissingClaims(t *testing.T) {
	tests := []struct {
		name   string
		claims *GoogleClaims
	}{
		{"empty sub", &GoogleClaims{Subject: "  ", Email: "alice@example.com", EmailVerified: true}},
		{"empty email", &GoogleClaims{Subject: "sub-1", Email: " ", EmailVerified: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, provider, _, _ := newTestService()
			provider.claims = tt.claims

			_, err := svc.LoginWithGoogle(context.Background(), loginInput())
			if !errors.Is(err, ErrInvalidIDToken) {
				t.Fatalf("error = %v, want ErrInvalidIDToken", err)
			}
			if repo.createCalls != 0 {
				t.Errorf("CreateUserWithAccount called %d times, want 0", repo.createCalls)
			}
		})
	}
}

func TestLoginWithGoogleReturningUser(t *testing.T) {
	svc, repo, provider, sessions, _ := newTestService()
	existing := &auth.User{ID: 7, Username: "alice", Email: "alice@example.com", IsActive: true}
	repo.byProvider[providerKey(ProviderGoogle, "sub-1")] = existing
	provider.claims = verifiedClaims("sub-1", "alice@example.com")

	user, err := svc.LoginWithGoogle(context.Background(), loginInput())
	if err != nil {
		t.Fatalf("LoginWithGoogle returned error: %v", err)
	}
	if user != existing {
		t.Errorf("user = %+v, want the existing row", user)
	}
	if repo.createCalls != 0 {
		t.Errorf("CreateUserWithAccount called %d times, want 0", repo.createCalls)
	}
	if sessions.calls != 0 {
		t.Errorf("IssueSession called %d times, want 0 (minting happens at exchange)", sessions.calls)
	}
}

func TestLoginWithGoogleReturningInactiveUser(t *testing.T) {
	svc, repo, provider, _, _ := newTestService()
	repo.byProvider[providerKey(ProviderGoogle, "sub-1")] = &auth.User{ID: 7, IsActive: false}
	provider.claims = verifiedClaims("sub-1", "alice@example.com")

	_, err := svc.LoginWithGoogle(context.Background(), loginInput())
	if !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("error = %v, want ErrAccountDisabled", err)
	}
}

func TestLoginWithGoogleCreatesUser(t *testing.T) {
	svc, repo, provider, sessions, _ := newTestService()
	provider.claims = verifiedClaims("sub-9", "Alice@Example.com")

	user, err := svc.LoginWithGoogle(context.Background(), loginInput())
	if err != nil {
		t.Fatalf("LoginWithGoogle returned error: %v", err)
	}

	if user.Email != "alice@example.com" {
		t.Errorf("email = %q, want lower-cased", user.Email)
	}
	if user.Role != "user" {
		t.Errorf("role = %q, want user", user.Role)
	}
	if user.PasswordHash != "" {
		t.Errorf("password hash = %q, want empty (Google users are passwordless)", user.PasswordHash)
	}
	if !user.EmailVerified {
		t.Error("email_verified = false, want true")
	}
	if !user.IsActive {
		t.Error("is_active = false, want true")
	}
	if !strings.HasPrefix(user.Username, "alice") {
		t.Errorf("username = %q, want it derived from the email local part", user.Username)
	}

	if len(repo.createdAccounts) != 1 {
		t.Fatalf("created accounts = %d, want 1", len(repo.createdAccounts))
	}
	account := repo.createdAccounts[0]
	if account.Provider != ProviderGoogle || account.ProviderUserID != "sub-9" {
		t.Errorf("account = %+v, want provider google and sub sub-9", account)
	}
	if account.Email != "alice@example.com" {
		t.Errorf("account email = %q, want the snapshot", account.Email)
	}

	if sessions.calls != 0 {
		t.Errorf("IssueSession called %d times, want 0", sessions.calls)
	}
}

func TestLoginWithGoogleProviderFailure(t *testing.T) {
	svc, _, provider, _, _ := newTestService()
	provider.err = fmt.Errorf("%w: google said no", ErrOAuthExchangeFailed)

	_, err := svc.LoginWithGoogle(context.Background(), loginInput())
	if !errors.Is(err, ErrOAuthExchangeFailed) {
		t.Fatalf("error = %v, want ErrOAuthExchangeFailed", err)
	}
}

func TestLoginWithGoogleRepositoryFailure(t *testing.T) {
	svc, repo, provider, _, _ := newTestService()
	provider.claims = verifiedClaims("sub-9", "alice@example.com")
	repo.getProviderErr = errors.New("database unavailable")

	_, err := svc.LoginWithGoogle(context.Background(), loginInput())
	if err == nil || !strings.Contains(err.Error(), "database unavailable") {
		t.Fatalf("error = %v, want the repository failure", err)
	}
}

func TestLoginWithGoogleRecoversFromConcurrentCreate(t *testing.T) {
	svc, repo, provider, _, _ := newTestService()
	provider.claims = verifiedClaims("sub-9", "alice@example.com")

	winner := &auth.User{ID: 42, Username: "alice", Email: "alice@example.com", IsActive: true}
	repo.createErrs = []error{ErrProviderAccountConflict}
	repo.onCreateErr = func() {
		repo.byProvider[providerKey(ProviderGoogle, "sub-9")] = winner
	}

	user, err := svc.LoginWithGoogle(context.Background(), loginInput())
	if err != nil {
		t.Fatalf("LoginWithGoogle returned error: %v", err)
	}
	if user.ID != winner.ID {
		t.Errorf("user ID = %d, want the concurrently created %d", user.ID, winner.ID)
	}
	if repo.createCalls != 1 {
		t.Errorf("create calls = %d, want 1", repo.createCalls)
	}
}

func TestLoginWithGoogleCannotRecoverFromConflict(t *testing.T) {
	svc, repo, provider, _, _ := newTestService()
	provider.claims = verifiedClaims("sub-9", "alice@example.com")
	repo.createErrs = []error{ErrProviderAccountConflict}

	_, err := svc.LoginWithGoogle(context.Background(), loginInput())
	if !errors.Is(err, ErrAccountConflict) {
		t.Fatalf("error = %v, want ErrAccountConflict", err)
	}
}

func TestLoginWithGoogleRetriesUsernameCollision(t *testing.T) {
	svc, repo, provider, _, _ := newTestService()
	provider.claims = verifiedClaims("sub-9", "alice@example.com")
	repo.createErrs = []error{ErrUsernameConflict, nil}

	user, err := svc.LoginWithGoogle(context.Background(), loginInput())
	if err != nil {
		t.Fatalf("LoginWithGoogle returned error: %v", err)
	}
	if repo.createCalls != 2 {
		t.Fatalf("create calls = %d, want 2", repo.createCalls)
	}
	if repo.createdUsers[0].Username == repo.createdUsers[1].Username {
		t.Errorf("both attempts used username %q", user.Username)
	}
}

func TestLoginWithGoogleUsernameCollisionsExhausted(t *testing.T) {
	svc, repo, provider, _, _ := newTestService()
	provider.claims = verifiedClaims("sub-9", "alice@example.com")
	repo.createErrs = []error{ErrUsernameConflict, ErrUsernameConflict, ErrUsernameConflict}

	_, err := svc.LoginWithGoogle(context.Background(), loginInput())
	if err == nil {
		t.Fatal("LoginWithGoogle accepted an exhausted username retry loop")
	}
	if !strings.Contains(err.Error(), "username collisions exhausted") {
		t.Errorf("error = %q, want the exhaustion message", err)
	}
	if repo.createCalls != maxUsernameAttempts {
		t.Errorf("create calls = %d, want %d", repo.createCalls, maxUsernameAttempts)
	}
}

// --- ExchangeLoginCode -----------------------------------------------------

func TestExchangeLoginCodeMintsSession(t *testing.T) {
	svc, repo, _, sessions, store := newTestService()
	user := &auth.User{ID: 5, Username: "alice", IsActive: true}
	repo.byID[user.ID] = user

	code, err := svc.IssueLoginCode(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("IssueLoginCode returned error: %v", err)
	}
	if code == "" {
		t.Fatal("IssueLoginCode returned an empty code")
	}

	result, err := svc.ExchangeLoginCode(context.Background(), ExchangeInput{
		Code:      code,
		UserAgent: "test-agent",
		IPAddress: "203.0.113.7",
	})
	if err != nil {
		t.Fatalf("ExchangeLoginCode returned error: %v", err)
	}
	if result.Token != "access-token" || result.RefreshToken != "refresh-token" {
		t.Errorf("result = %+v, want the session issuer's tokens", result)
	}
	if sessions.calls != 1 || sessions.user != user {
		t.Errorf("IssueSession calls = %d, user = %+v", sessions.calls, sessions.user)
	}
	if sessions.ua != "test-agent" || sessions.ip != "203.0.113.7" {
		t.Errorf("audit fields = %q/%q", sessions.ua, sessions.ip)
	}

	// The entry was deleted on read.
	if _, ok := store.Take(context.Background(), code); ok {
		t.Error("code is still usable after exchange")
	}
}

func TestExchangeLoginCodeRejectsReuse(t *testing.T) {
	svc, repo, _, sessions, _ := newTestService()
	repo.byID[5] = &auth.User{ID: 5, IsActive: true}

	code, _ := svc.IssueLoginCode(context.Background(), 5)
	if _, err := svc.ExchangeLoginCode(context.Background(), ExchangeInput{Code: code}); err != nil {
		t.Fatalf("first exchange failed: %v", err)
	}

	_, err := svc.ExchangeLoginCode(context.Background(), ExchangeInput{Code: code})
	if !errors.Is(err, ErrInvalidLoginCode) {
		t.Fatalf("second exchange error = %v, want ErrInvalidLoginCode", err)
	}
	if sessions.calls != 1 {
		t.Errorf("IssueSession calls = %d, want 1", sessions.calls)
	}
}

func TestExchangeLoginCodeRejectsUnknownAndExpired(t *testing.T) {
	svc, repo, _, sessions, store := newTestService()
	repo.byID[5] = &auth.User{ID: 5, IsActive: true}

	if _, err := svc.ExchangeLoginCode(context.Background(), ExchangeInput{Code: "not-a-code"}); !errors.Is(err, ErrInvalidLoginCode) {
		t.Fatalf("unknown code error = %v, want ErrInvalidLoginCode", err)
	}

	base := time.Now()
	store.now = func() time.Time { return base }
	code, _ := svc.IssueLoginCode(context.Background(), 5)

	store.now = func() time.Time { return base.Add(LoginCodeTTL + time.Second) }
	if _, err := svc.ExchangeLoginCode(context.Background(), ExchangeInput{Code: code}); !errors.Is(err, ErrInvalidLoginCode) {
		t.Fatalf("expired code error = %v, want ErrInvalidLoginCode", err)
	}

	if sessions.calls != 0 {
		t.Errorf("IssueSession calls = %d, want 0", sessions.calls)
	}
}

func TestExchangeLoginCodeRejectsDisabledUser(t *testing.T) {
	svc, repo, _, sessions, _ := newTestService()
	repo.byID[5] = &auth.User{ID: 5, IsActive: false}

	code, _ := svc.IssueLoginCode(context.Background(), 5)
	_, err := svc.ExchangeLoginCode(context.Background(), ExchangeInput{Code: code})
	if !errors.Is(err, ErrAccountDisabled) {
		t.Fatalf("error = %v, want ErrAccountDisabled", err)
	}
	if sessions.calls != 0 {
		t.Errorf("IssueSession calls = %d, want 0", sessions.calls)
	}
}

func TestExchangeLoginCodeRejectsDeletedUser(t *testing.T) {
	svc, _, _, sessions, store := newTestService()

	code, _ := svc.IssueLoginCode(context.Background(), 5)
	_, err := svc.ExchangeLoginCode(context.Background(), ExchangeInput{Code: code})
	if !errors.Is(err, ErrInvalidLoginCode) {
		t.Fatalf("error = %v, want ErrInvalidLoginCode", err)
	}
	if sessions.calls != 0 {
		t.Errorf("IssueSession calls = %d, want 0", sessions.calls)
	}
	if _, ok := store.Take(context.Background(), code); ok {
		t.Error("code survived a failed exchange")
	}
}

func TestExchangeLoginCodePropagatesIssuerFailure(t *testing.T) {
	svc, repo, _, sessions, _ := newTestService()
	repo.byID[5] = &auth.User{ID: 5, IsActive: true}
	sessions.err = errors.New("signing failed")

	code, _ := svc.IssueLoginCode(context.Background(), 5)
	_, err := svc.ExchangeLoginCode(context.Background(), ExchangeInput{Code: code})
	if err == nil || !strings.Contains(err.Error(), "signing failed") {
		t.Fatalf("error = %v, want the issuer failure", err)
	}
}

func TestLoginWithGoogleExistingEmail(t *testing.T) {
	loggedIn := time.Now()
	local := func(email string) *auth.User {
		return &auth.User{ID: 42, Email: email, PasswordHash: "hash", Role: "user", IsActive: true}
	}

	tests := []struct {
		name                string
		email, hostedDomain string
		mutate              func(*auth.User)
		wantErr             error
		wantLinked          bool
		wantReplaced        bool
	}{
		{name: "verified gmail is linked", email: "a@gmail.com",
			mutate: func(u *auth.User) { u.EmailVerified = true }, wantLinked: true},
		{name: "verified workspace is linked", email: "a@corp.example", hostedDomain: "corp.example",
			mutate: func(u *auth.User) { u.EmailVerified = true }, wantLinked: true},
		{name: "verified other domain is refused", email: "a@example.com",
			mutate: func(u *auth.User) { u.EmailVerified = true }, wantErr: ErrAccountConflict},
		{name: "pending registration is replaced", email: "a@gmail.com",
			mutate: func(*auth.User) {}, wantReplaced: true},
		{name: "used unverified account is refused", email: "a@gmail.com",
			mutate: func(u *auth.User) { u.LastLoginAt = &loggedIn }, wantErr: ErrAccountUnverified},
		{name: "disabled account is refused", email: "a@gmail.com",
			mutate: func(u *auth.User) { u.EmailVerified, u.IsActive = true, false }, wantErr: ErrAccountDisabled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, provider, _, _ := newTestService()
			provider.claims = verifiedClaims("sub-1", tt.email)
			provider.claims.HostedDomain = tt.hostedDomain
			existing := local(tt.email)
			tt.mutate(existing)
			repo.byEmail[tt.email] = existing

			user, err := svc.LoginWithGoogle(context.Background(), loginInput())
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("error = %v, want %v", err, tt.wantErr)
			}
			if got := len(repo.linked) == 1; got != tt.wantLinked {
				t.Errorf("linked = %v, want %v", got, tt.wantLinked)
			}
			if got := len(repo.deleted) == 1; got != tt.wantReplaced {
				t.Errorf("pending replaced = %v, want %v", got, tt.wantReplaced)
			}
			if tt.wantLinked && user.ID != 42 {
				t.Errorf("signed in as %d, want the existing account", user.ID)
			}
			if tt.wantReplaced && (user.PasswordHash != "" || repo.createCalls != 1) {
				t.Errorf("replacement kept the old password or was not created: %+v", user)
			}
		})
	}
}

func TestLoginWithGoogleRefusesSecondIdentity(t *testing.T) {
	svc, repo, provider, _, _ := newTestService()
	provider.claims = verifiedClaims("sub-2", "a@gmail.com")
	repo.byEmail["a@gmail.com"] = &auth.User{ID: 42, IsActive: true, EmailVerified: true, Role: "user"}
	repo.linkErr = ErrUserAccountConflict

	if _, err := svc.LoginWithGoogle(context.Background(), loginInput()); !errors.Is(err, ErrAccountConflict) {
		t.Fatalf("error = %v, want ErrAccountConflict", err)
	}
}
