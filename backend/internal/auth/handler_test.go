package auth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"
	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/identity"
)

// --- logout handler --------------------------------------------------------

// errorEnvelope mirrors the shared wire error shape without importing httpx.
type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// postLogout invokes the real handler directly. The route is public, so no
// Authorization header is involved.
func postLogout(t *testing.T, svc *auth.Service, body string) *httptest.ResponseRecorder {
	t.Helper()

	handler := auth.NewHandler(svc)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.Logout(rec, req)
	return rec
}

func assertNoContent(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusNoContent, rec.Body.String())
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("204 must have no body, got %q", rec.Body.String())
	}
}

func assertErrorCode(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()

	if rec.Code != wantStatus {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, wantStatus, rec.Body.String())
	}

	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope: %v (body %q)", err, rec.Body.String())
	}
	if env.Error.Code != wantCode {
		t.Fatalf("code = %q, want %q (body %q)", env.Error.Code, wantCode, rec.Body.String())
	}
}

func TestLogoutHandlerDeletesSession(t *testing.T) {
	users := &fakeUserRepository{user: newUser(t, testPassword)}
	tokens := newFakeRefreshRepository()
	svc := newService(users, tokens)

	res, err := svc.Login(context.Background(), auth.LoginInput{Identifier: "alice", Password: testPassword})
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	rec := postLogout(t, svc, `{"refresh_token":"`+res.RefreshToken+`"}`)

	assertNoContent(t, rec)
	if _, ok := tokens.tokens[sha256Hex(res.RefreshToken)]; ok {
		t.Fatal("logout must delete the session row")
	}
}

// TestLogoutHandlerHidesTokenValidity is the security property behind the 204s:
// a valid token, a repeated token and a forged token are indistinguishable, so
// /logout can never be used as a refresh-token validity oracle.
func TestLogoutHandlerHidesTokenValidity(t *testing.T) {
	users := &fakeUserRepository{user: newUser(t, testPassword)}
	tokens := newFakeRefreshRepository()
	svc := newService(users, tokens)

	res, err := svc.Login(context.Background(), auth.LoginInput{Identifier: "alice", Password: testPassword})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	valid := `{"refresh_token":"` + res.RefreshToken + `"}`

	assertNoContent(t, postLogout(t, svc, valid)) // first: deletes the row
	assertNoContent(t, postLogout(t, svc, valid)) // repeat: nothing to delete

	forged := postLogout(t, svc, `{"refresh_token":"forged-token"}`)
	assertNoContent(t, forged)

	blank := postLogout(t, svc, `{"refresh_token":"   "}`)
	assertErrorCode(t, blank, http.StatusBadRequest, "invalid_input")
}

func TestLogoutHandlerRejectsEmptyToken(t *testing.T) {
	svc := newService(&fakeUserRepository{}, newFakeRefreshRepository())

	rec := postLogout(t, svc, `{"refresh_token":""}`)

	assertErrorCode(t, rec, http.StatusBadRequest, "invalid_input")
}

func TestLogoutHandlerRejectsUnknownField(t *testing.T) {
	svc := newService(&fakeUserRepository{}, newFakeRefreshRepository())

	rec := postLogout(t, svc, `{"refresh_token":"x","unexpected":true}`)

	assertErrorCode(t, rec, http.StatusBadRequest, "invalid_body")
}

func TestLogoutHandlerRejectsMultipleJSONValues(t *testing.T) {
	svc := newService(&fakeUserRepository{}, newFakeRefreshRepository())

	rec := postLogout(t, svc, `{"refresh_token":"x"}{"refresh_token":"y"}`)

	assertErrorCode(t, rec, http.StatusBadRequest, "invalid_body")
}

func TestLogoutHandlerRejectsOversizedBody(t *testing.T) {
	svc := newService(&fakeUserRepository{}, newFakeRefreshRepository())

	// One byte past the 1 MiB cap enforced by httpx.DecodeJSON.
	rec := postLogout(t, svc, `{"refresh_token":"`+strings.Repeat("a", 1<<20)+`"}`)

	assertErrorCode(t, rec, http.StatusRequestEntityTooLarge, "payload_too_large")
}

// --- login handler ---------------------------------------------------------

func postLogin(t *testing.T, svc *auth.Service, body string) *httptest.ResponseRecorder {
	t.Helper()

	handler := auth.NewHandler(svc)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	handler.Login(rec, req)
	return rec
}

// TestLoginHandlerAcceptsEmailInUsernameField pins the wire contract: the JSON
// field is still named "username", but an email address in it must authenticate
// the same account.
func TestLoginHandlerAcceptsEmailInUsernameField(t *testing.T) {
	users := &fakeUserRepository{user: newUser(t, testPassword)}
	svc := newService(users, newFakeRefreshRepository())

	rec := postLogin(t, svc, `{"username":"alice@example.com","password":"`+testPassword+`"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body %q)", rec.Code, http.StatusOK, rec.Body.String())
	}

	var body struct {
		Token string `json:"token"`
		User  struct {
			Email string `json:"email"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode login response: %v (body %q)", err, rec.Body.String())
	}
	if body.Token == "" {
		t.Fatal("a successful login must include an access token")
	}
	if body.User.Email != "alice@example.com" {
		t.Fatalf("user.email = %q, want alice@example.com", body.User.Email)
	}
}

func TestLogoutHandlerReportsRepositoryFailure(t *testing.T) {
	tokens := newFakeRefreshRepository()
	tokens.deleteErr = errors.New("delete failed")
	svc := newService(&fakeUserRepository{}, tokens)

	rec := postLogout(t, svc, `{"refresh_token":"some-token"}`)

	assertErrorCode(t, rec, http.StatusInternalServerError, "internal_error")
}

// --- change password handler -----------------------------------------------

// postChangePassword invokes the handler directly. withIdentity mirrors the
// context RequireAuth would have populated; without it the handler must answer
// 401 instead of trusting a zero user ID.
func postChangePassword(t *testing.T, svc *auth.Service, withIdentity bool, body string) *httptest.ResponseRecorder {
	t.Helper()

	handler := auth.NewHandler(svc)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if withIdentity {
		req = req.WithContext(identity.WithUserID(req.Context(), 42))
	}
	rec := httptest.NewRecorder()

	handler.ChangePassword(rec, req)
	return rec
}

func TestChangePasswordHandlerUpdatesHash(t *testing.T) {
	users := &fakeUserRepository{user: newUser(t, testPassword)}
	svc := newService(users, newFakeRefreshRepository())

	rec := postChangePassword(t, svc, true,
		`{"current_password":"`+testPassword+`","new_password":"a brand new password"}`)

	assertNoContent(t, rec)
	if users.updatePasswordCalls != 1 {
		t.Fatalf("password updated %d times, want 1", users.updatePasswordCalls)
	}
}

func TestChangePasswordHandlerMissingIdentity(t *testing.T) {
	svc := newService(&fakeUserRepository{user: newUser(t, testPassword)}, newFakeRefreshRepository())

	rec := postChangePassword(t, svc, false,
		`{"current_password":"`+testPassword+`","new_password":"a brand new password"}`)

	assertErrorCode(t, rec, http.StatusUnauthorized, "unauthorized")
}

func TestChangePasswordHandlerWrongCurrentPassword(t *testing.T) {
	svc := newService(&fakeUserRepository{user: newUser(t, testPassword)}, newFakeRefreshRepository())

	rec := postChangePassword(t, svc, true,
		`{"current_password":"not-the-password","new_password":"a brand new password"}`)

	assertErrorCode(t, rec, http.StatusUnauthorized, "invalid_credentials")
}

func TestChangePasswordHandlerLockedAccount(t *testing.T) {
	user := newUser(t, testPassword)
	lockUntil(t, user, time.Now().Add(10*time.Minute))
	svc := newService(&fakeUserRepository{user: user}, newFakeRefreshRepository())

	rec := postChangePassword(t, svc, true,
		`{"current_password":"`+testPassword+`","new_password":"a brand new password"}`)

	assertErrorCode(t, rec, http.StatusLocked, "account_locked")
}

func TestChangePasswordHandlerRejectsInvalidNewPassword(t *testing.T) {
	svc := newService(&fakeUserRepository{user: newUser(t, testPassword)}, newFakeRefreshRepository())

	rec := postChangePassword(t, svc, true,
		`{"current_password":"`+testPassword+`","new_password":"short"}`)

	assertErrorCode(t, rec, http.StatusBadRequest, "invalid_input")
}

func TestChangePasswordHandlerRejectsUnknownField(t *testing.T) {
	svc := newService(&fakeUserRepository{user: newUser(t, testPassword)}, newFakeRefreshRepository())

	rec := postChangePassword(t, svc, true,
		`{"current_password":"`+testPassword+`","new_password":"a brand new password","unexpected":true}`)

	assertErrorCode(t, rec, http.StatusBadRequest, "invalid_body")
}

func TestChangePasswordHandlerReportsRepositoryFailure(t *testing.T) {
	users := &fakeUserRepository{user: newUser(t, testPassword)}
	users.updatePasswordErr = errors.New("update failed")
	svc := newService(users, newFakeRefreshRepository())

	rec := postChangePassword(t, svc, true,
		`{"current_password":"`+testPassword+`","new_password":"a brand new password"}`)

	assertErrorCode(t, rec, http.StatusInternalServerError, "internal_error")
}
