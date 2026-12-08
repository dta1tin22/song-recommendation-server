package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"

	"github.com/go-chi/chi/v5"
)

const (
	testFrontendURL = "https://app.example.com"
	testStateTTL    = 10 * time.Minute
)

// fakeLoginService scripts the handler's four service calls.
type fakeLoginService struct {
	user       *auth.User
	loginErr   error
	loginCalls int
	loginInput LoginInput

	code           string
	codeErr        error
	issuedUserID   int64
	issueCodeCalls int

	result        *auth.Result
	exchangeErr   error
	exchangeCalls int
	exchangeInput ExchangeInput
}

func (f *fakeLoginService) AuthURL(state, codeChallenge string) string {
	return "https://accounts.google.com/o/oauth2/auth?state=" + url.QueryEscape(state) +
		"&code_challenge=" + url.QueryEscape(codeChallenge) + "&code_challenge_method=S256"
}

func (f *fakeLoginService) LoginWithGoogle(_ context.Context, in LoginInput) (*auth.User, error) {
	f.loginCalls++
	f.loginInput = in
	return f.user, f.loginErr
}

func (f *fakeLoginService) IssueLoginCode(_ context.Context, userID int64) (string, error) {
	f.issueCodeCalls++
	f.issuedUserID = userID
	return f.code, f.codeErr
}

func (f *fakeLoginService) ExchangeLoginCode(_ context.Context, in ExchangeInput) (*auth.Result, error) {
	f.exchangeCalls++
	f.exchangeInput = in
	return f.result, f.exchangeErr
}

func newTestHandler() (*Handler, *fakeLoginService) {
	svc := &fakeLoginService{
		user: &auth.User{ID: 5, Username: "alice", Email: "alice@example.com", IsActive: true},
		code: "one-time-code",
		result: &auth.Result{
			Token:            "access-token",
			ExpiresAt:        time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			RefreshToken:     "refresh-token",
			RefreshExpiresAt: time.Date(2026, 1, 8, 0, 0, 0, 0, time.UTC),
			User:             &auth.User{ID: 5, Username: "alice", Email: "alice@example.com", Role: "user", IsActive: true},
		},
	}

	handler := NewHandler(svc, HandlerConfig{
		FrontendURL:  testFrontendURL,
		StateTTL:     testStateTTL,
		CookieSecret: []byte(strings.Repeat("k", 32)),
		CookieSecure: false,
	})

	return handler, svc
}

func newTestRouter(handler *Handler) *chi.Mux {
	r := chi.NewRouter()
	r.Route("/api/v1/auth/google", func(r chi.Router) {
		handler.Routes(r)
	})
	return r
}

// findCookie returns the named Set-Cookie header, or nil.
func findCookie(t *testing.T, resp *http.Response, name string) *http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func redirectLocation(t *testing.T, rec *httptest.ResponseRecorder) *url.URL {
	t.Helper()
	if rec.Code != http.StatusFound {
		t.Fatalf("status = %d, want 302", rec.Code)
	}
	location := rec.Header().Get("Location")
	if location == "" {
		t.Fatal("no Location header on a redirect")
	}
	u, err := url.Parse(location)
	if err != nil {
		t.Fatalf("Location %q is not a URL: %v", location, err)
	}
	return u
}

// --- GET /login ------------------------------------------------------------

func TestLoginStartsFlow(t *testing.T) {
	handler, svc := newTestHandler()
	rec := httptest.NewRecorder()
	newTestRouter(handler).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/login", nil))

	location := redirectLocation(t, rec)
	if location.Host != "accounts.google.com" {
		t.Errorf("redirect host = %q, want accounts.google.com", location.Host)
	}

	cookie := findCookie(t, rec.Result(), CookieName)
	if cookie == nil {
		t.Fatal("login did not set the state cookie")
	}
	if !cookie.HttpOnly {
		t.Error("state cookie is not HttpOnly")
	}
	if cookie.Secure {
		t.Error("state cookie is Secure for a plain-http dev configuration")
	}
	if cookie.SameSite != http.SameSiteLaxMode {
		t.Errorf("SameSite = %v, want Lax", cookie.SameSite)
	}
	if cookie.Path != cookiePath {
		t.Errorf("Path = %q, want %q", cookie.Path, cookiePath)
	}
	if cookie.MaxAge != int(testStateTTL.Seconds()) {
		t.Errorf("MaxAge = %d, want %d", cookie.MaxAge, int(testStateTTL.Seconds()))
	}

	// The signed cookie must carry the same state the provider URL does, plus a
	// verifier whose S256 challenge is in the URL.
	state, err := handler.signer.decode(cookie.Value)
	if err != nil {
		t.Fatalf("state cookie does not verify: %v", err)
	}
	if got := location.Query().Get("state"); got != state.State {
		t.Errorf("URL state = %q, cookie state = %q", got, state.State)
	}
	if got := location.Query().Get("code_challenge"); got != codeChallengeS256(state.Verifier) {
		t.Errorf("code_challenge = %q, want the S256 of the cookie verifier", got)
	}
	if state.Verifier == "" {
		t.Error("state cookie carries no PKCE verifier")
	}

	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
	if svc.loginCalls != 0 {
		t.Error("/login must not call the login service")
	}
}

func TestLoginSecureCookieWhenConfigured(t *testing.T) {
	handler, _ := newTestHandler()
	handler.cfg.CookieSecure = true

	rec := httptest.NewRecorder()
	newTestRouter(handler).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/login", nil))

	cookie := findCookie(t, rec.Result(), CookieName)
	if cookie == nil {
		t.Fatal("login did not set the state cookie")
	}
	if !cookie.Secure {
		t.Error("state cookie is not Secure in an https configuration")
	}
}

func TestLoginRateLimited(t *testing.T) {
	handler, _ := newTestHandler()
	router := newTestRouter(handler)

	var rec *httptest.ResponseRecorder
	for i := 0; i < requestsPerMinute; i++ {
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/login", nil))
		if rec.Code != http.StatusFound {
			t.Fatalf("request %d: status = %d, want 302", i, rec.Code)
		}
	}

	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/login", nil))

	location := redirectLocation(t, rec)
	if location.Path != "/login" || location.Query().Get("error") != errorFailed {
		t.Errorf("Location = %q, want the frontend google_failed redirect", location)
	}
}

// --- GET /callback ---------------------------------------------------------

// callbackRequest builds a callback request carrying a valid signed cookie.
func callbackRequest(t *testing.T, handler *Handler, mutate func(*url.Values, *stateCookie)) *http.Request {
	t.Helper()

	payload := stateCookie{
		State:     "expected-state",
		Verifier:  "verifier-value",
		ExpiresAt: handler.signer.now().Add(testStateTTL).Unix(),
	}
	values := url.Values{"code": {"auth-code"}, "state": {payload.State}}
	if mutate != nil {
		mutate(&values, &payload)
	}

	value, err := handler.signer.encode(payload)
	if err != nil {
		t.Fatalf("encode state cookie: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/callback?"+values.Encode(), nil)
	req.Header.Set("User-Agent", "test-agent")
	req.AddCookie(&http.Cookie{Name: CookieName, Value: value})
	return req
}

func TestCallbackSuccess(t *testing.T) {
	handler, svc := newTestHandler()
	rec := httptest.NewRecorder()
	newTestRouter(handler).ServeHTTP(rec, callbackRequest(t, handler, nil))

	location := redirectLocation(t, rec)
	if location.Scheme+"://"+location.Host+location.Path != testFrontendURL+"/auth/callback" {
		t.Errorf("Location = %q, want the frontend callback page", location)
	}
	if got := location.Query().Get("code"); got != "one-time-code" {
		t.Errorf("code = %q, want the one-time code", got)
	}

	// The verifier from the cookie is what the service sends to Google.
	if svc.loginInput.Code != "auth-code" || svc.loginInput.CodeVerifier != "verifier-value" {
		t.Errorf("service input = %+v", svc.loginInput)
	}
	if svc.loginInput.UserAgent != "test-agent" {
		t.Errorf("UserAgent = %q, want it forwarded from the request", svc.loginInput.UserAgent)
	}
	if svc.issuedUserID != svc.user.ID {
		t.Errorf("IssueLoginCode user = %d, want %d", svc.issuedUserID, svc.user.ID)
	}

	assertCookieCleared(t, rec)
}

func TestCallbackProviderError(t *testing.T) {
	handler, svc := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/callback?error=access_denied&state=expected-state", nil)
	rec := httptest.NewRecorder()
	newTestRouter(handler).ServeHTTP(rec, req)

	location := redirectLocation(t, rec)
	if got := location.Query().Get("error"); got != errorCancelled {
		t.Errorf("error = %q, want %q", got, errorCancelled)
	}
	if svc.loginCalls != 0 {
		t.Error("the service was called for a provider error")
	}
	assertCookieCleared(t, rec)
}

func TestCallbackMissingCookie(t *testing.T) {
	handler, svc := newTestHandler()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/callback?code=auth-code&state=expected-state", nil)
	rec := httptest.NewRecorder()
	newTestRouter(handler).ServeHTTP(rec, req)

	location := redirectLocation(t, rec)
	if got := location.Query().Get("error"); got != "invalid_state" {
		t.Errorf("error = %q, want invalid_state", got)
	}
	if svc.loginCalls != 0 {
		t.Error("the service was called without a state cookie")
	}
	assertCookieCleared(t, rec)
}

func TestCallbackRejectsBadCookie(t *testing.T) {
	tests := []struct {
		name string
		// mutate adjusts the payload before it is signed, so the cookie is
		// internally consistent and only the specific defect applies.
		mutate func(*stateCookie)
		// tamper alters the signed value after encoding.
		tamper func(string) string
	}{
		{
			name:   "expired",
			mutate: func(p *stateCookie) { p.ExpiresAt = time.Now().Add(-time.Minute).Unix() },
		},
		{
			name:   "tampered signature",
			tamper: func(v string) string { return v[:len(v)-1] + flipLastBase64Char(v) },
		},
		{
			name:   "malformed",
			tamper: func(string) string { return "not-a-signed-cookie" },
		},
		{
			name:   "empty payload",
			tamper: func(string) string { return ".signature" },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, svc := newTestHandler()

			payload := stateCookie{
				State:     "expected-state",
				Verifier:  "verifier-value",
				ExpiresAt: handler.signer.now().Add(testStateTTL).Unix(),
			}
			if tt.mutate != nil {
				tt.mutate(&payload)
			}
			value, err := handler.signer.encode(payload)
			if err != nil {
				t.Fatalf("encode state cookie: %v", err)
			}
			if tt.tamper != nil {
				value = tt.tamper(value)
			}

			req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/google/callback?code=auth-code&state=expected-state", nil)
			req.AddCookie(&http.Cookie{Name: CookieName, Value: value})
			rec := httptest.NewRecorder()
			newTestRouter(handler).ServeHTTP(rec, req)

			location := redirectLocation(t, rec)
			if got := location.Query().Get("error"); got != "invalid_state" {
				t.Errorf("error = %q, want invalid_state", got)
			}
			if svc.loginCalls != 0 {
				t.Error("the service was called with an invalid state cookie")
			}
			assertCookieCleared(t, rec)
		})
	}
}

func TestCallbackRejectsStateMismatch(t *testing.T) {
	handler, svc := newTestHandler()
	req := callbackRequest(t, handler, func(v *url.Values, _ *stateCookie) {
		v.Set("state", "a-different-state")
	})
	rec := httptest.NewRecorder()
	newTestRouter(handler).ServeHTTP(rec, req)

	location := redirectLocation(t, rec)
	if got := location.Query().Get("error"); got != "invalid_state" {
		t.Errorf("error = %q, want invalid_state", got)
	}
	if svc.loginCalls != 0 {
		t.Error("the service was called for a state mismatch")
	}
	assertCookieCleared(t, rec)
}

func TestCallbackMissingCode(t *testing.T) {
	handler, svc := newTestHandler()
	req := callbackRequest(t, handler, func(v *url.Values, _ *stateCookie) {
		v.Del("code")
	})
	rec := httptest.NewRecorder()
	newTestRouter(handler).ServeHTTP(rec, req)

	location := redirectLocation(t, rec)
	if got := location.Query().Get("error"); got != errorFailed {
		t.Errorf("error = %q, want %q", got, errorFailed)
	}
	if svc.loginCalls != 0 {
		t.Error("the service was called without an authorization code")
	}
}

func TestCallbackMapsServiceErrors(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{ErrEmailNotVerified, "email_not_verified"},
		{ErrAccountUnverified, "account_unverified"},
		{ErrAccountConflict, "account_conflict"},
		{ErrAccountDisabled, "account_disabled"},
		{ErrInvalidState, "invalid_state"},
		{ErrOAuthExchangeFailed, errorFailed},
		{ErrInvalidIDToken, errorFailed},
		{errors.New("database down"), errorFailed},
	}

	for _, tt := range tests {
		t.Run(tt.want+"_"+tt.err.Error(), func(t *testing.T) {
			handler, svc := newTestHandler()
			svc.loginErr = tt.err

			rec := httptest.NewRecorder()
			newTestRouter(handler).ServeHTTP(rec, callbackRequest(t, handler, nil))

			location := redirectLocation(t, rec)
			if got := location.Query().Get("error"); got != tt.want {
				t.Errorf("error = %q, want %q", got, tt.want)
			}
			if svc.issueCodeCalls != 0 {
				t.Error("a login code was issued after a failed login")
			}
			assertCookieCleared(t, rec)
		})
	}
}

func TestCallbackIssueCodeFailure(t *testing.T) {
	handler, svc := newTestHandler()
	svc.codeErr = errors.New("store full")

	rec := httptest.NewRecorder()
	newTestRouter(handler).ServeHTTP(rec, callbackRequest(t, handler, nil))

	location := redirectLocation(t, rec)
	if got := location.Query().Get("error"); got != errorFailed {
		t.Errorf("error = %q, want %q", got, errorFailed)
	}
	assertCookieCleared(t, rec)
}

// Every redirect out of the callback must expire the state cookie, including
// failures, so a captured cookie cannot be replayed.
func assertCookieCleared(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	cookie := findCookie(t, rec.Result(), CookieName)
	if cookie == nil {
		t.Fatal("callback did not clear the state cookie")
	}
	if cookie.MaxAge >= 0 {
		t.Errorf("state cookie MaxAge = %d, want a negative value (delete)", cookie.MaxAge)
	}
	if cookie.Value != "" {
		t.Errorf("state cookie value = %q, want empty", cookie.Value)
	}
}

// flipLastBase64Char changes the final character of a base64url string so the
// signature no longer matches.
func flipLastBase64Char(value string) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	last := value[len(value)-1]
	for _, r := range alphabet {
		if byte(r) != last {
			return string(r)
		}
	}
	return "A"
}

// --- POST /exchange --------------------------------------------------------

func newExchangeRequest(body string) *http.Request {
	return httptest.NewRequest(http.MethodPost, "/api/v1/auth/google/exchange", strings.NewReader(body))
}

func TestExchangeReturnsLoginPayload(t *testing.T) {
	handler, svc := newTestHandler()
	rec := httptest.NewRecorder()
	newTestRouter(handler).ServeHTTP(rec, newExchangeRequest(`{"code":"one-time-code"}`))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}

	var body auth.LoginResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not a login payload: %v", err)
	}
	if body.Token != "access-token" || body.RefreshToken != "refresh-token" {
		t.Errorf("body = %+v, want the minted pair", body)
	}
	if body.User.Username != "alice" {
		t.Errorf("user = %+v", body.User)
	}
	if svc.exchangeInput.Code != "one-time-code" {
		t.Errorf("service got code %q", svc.exchangeInput.Code)
	}
}

func TestExchangeMapsErrors(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode int
		wantBody string
	}{
		{"unknown code", ErrInvalidLoginCode, http.StatusUnauthorized, "invalid_code"},
		{"disabled account", ErrAccountDisabled, http.StatusForbidden, "account_disabled"},
		{"unexpected", errors.New("signing failed"), http.StatusInternalServerError, "internal_error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, svc := newTestHandler()
			svc.exchangeErr = tt.err

			rec := httptest.NewRecorder()
			newTestRouter(handler).ServeHTTP(rec, newExchangeRequest(`{"code":"one-time-code"}`))

			if rec.Code != tt.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantCode)
			}
			if !strings.Contains(rec.Body.String(), `"`+tt.wantBody+`"`) {
				t.Errorf("body = %s, want code %q", rec.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestExchangeRejectsBadBody(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"empty", ""},
		{"malformed", `{"code":`},
		{"unknown field", `{"code":"x","extra":1}`},
		{"wrong type", `{"code":123}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler, svc := newTestHandler()
			rec := httptest.NewRecorder()
			newTestRouter(handler).ServeHTTP(rec, newExchangeRequest(tt.body))

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			if svc.exchangeCalls != 0 {
				t.Error("the service was called for an invalid body")
			}
		})
	}
}

func TestExchangeRateLimited(t *testing.T) {
	handler, _ := newTestHandler()
	router := newTestRouter(handler)

	for i := 0; i < requestsPerMinute; i++ {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, newExchangeRequest(`{"code":"one-time-code"}`))
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", i, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, newExchangeRequest(`{"code":"one-time-code"}`))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", rec.Code)
	}
}

// The frontend whitelist and the handler's error vocabulary must not drift.
func TestFrontendErrorCodesAreStable(t *testing.T) {
	want := map[string]bool{
		"google_cancelled":   true,
		"invalid_state":      true,
		"email_not_verified": true,
		"account_unverified": true,
		"account_conflict":   true,
		"account_disabled":   true,
		"google_failed":      true,
	}
	if len(frontendErrorCodes) != len(want) {
		t.Fatalf("frontendErrorCodes = %v, want %d entries", frontendErrorCodes, len(want))
	}
	for _, code := range frontendErrorCodes {
		if !want[code] {
			t.Errorf("unexpected frontend error code %q", code)
		}
	}
}
