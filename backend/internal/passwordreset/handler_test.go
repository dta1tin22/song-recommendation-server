package passwordreset

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"

	"github.com/go-chi/chi/v5"
)

// fakeService records calls and returns canned errors.
type fakeService struct {
	requestErr, resetErr error
	requested            []string
	resetCalls           int
}

func (f *fakeService) RequestReset(_ context.Context, email string) error {
	f.requested = append(f.requested, email)
	return f.requestErr
}

func (f *fakeService) ResetPassword(context.Context, string, string) error {
	f.resetCalls++
	return f.resetErr
}

func newTestHandler(svc ResetService) http.Handler {
	r := chi.NewRouter()
	r.Route("/auth", func(r chi.Router) {
		NewHandler(svc).Routes(r)
	})
	return r
}

func post(h http.Handler, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	return body.Error.Code
}

func TestForgotAlwaysAnswersAccepted(t *testing.T) {
	svc := &fakeService{}
	h := newTestHandler(svc)

	rec := post(h, "/auth/password/forgot", `{"email":"alice@example.com"}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want 202", rec.Code)
	}
	if len(svc.requested) != 1 || svc.requested[0] != "alice@example.com" {
		t.Errorf("requested = %v", svc.requested)
	}

	// The body must be identical for every address; the fake cannot tell them
	// apart, so this pins that the handler adds no per-account detail.
	other := post(h, "/auth/password/forgot", `{"email":"nobody@example.com"}`)
	if other.Code != rec.Code || other.Body.String() != rec.Body.String() {
		t.Errorf("responses differ between addresses: %q vs %q", rec.Body, other.Body)
	}
}

func TestForgotMapsErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		body       string
		wantStatus int
		wantCode   string
	}{
		{"malformed email", fmt.Errorf("%w: email is not a valid address", auth.ErrInvalidInput), `{"email":"x"}`, 400, "invalid_input"},
		{"storage failure", errors.New("db down"), `{"email":"a@example.com"}`, 500, "internal_error"},
		{"unknown field", nil, `{"email":"a@example.com","admin":true}`, 400, "invalid_body"},
		{"not json", nil, `nope`, 400, "invalid_body"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := post(newTestHandler(&fakeService{requestErr: tt.err}), "/auth/password/forgot", tt.body)
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := errorCode(t, rec); got != tt.wantCode {
				t.Errorf("code = %q, want %q", got, tt.wantCode)
			}
		})
	}
}

func TestForgotRateLimitsPerEmail(t *testing.T) {
	svc := &fakeService{}
	h := newTestHandler(svc)

	for i := 1; i <= forgotPerEmail; i++ {
		if rec := post(h, "/auth/password/forgot", `{"email":"Alice@example.com"}`); rec.Code != http.StatusAccepted {
			t.Fatalf("request %d: status = %d, want 202", i, rec.Code)
		}
	}

	// Same mailbox, different spelling: the limit is on the normalised address.
	rec := post(h, "/auth/password/forgot", `{"email":" alice@EXAMPLE.com "}`)
	if rec.Code != http.StatusTooManyRequests || errorCode(t, rec) != "too_many_requests" {
		t.Errorf("over the limit: status = %d, want 429", rec.Code)
	}
	if len(svc.requested) != forgotPerEmail {
		t.Errorf("service called %d times, want %d: a limited request must not reach it", len(svc.requested), forgotPerEmail)
	}

	// Another mailbox is unaffected.
	if rec := post(h, "/auth/password/forgot", `{"email":"bob@example.com"}`); rec.Code != http.StatusAccepted {
		t.Errorf("other address: status = %d, want 202", rec.Code)
	}
}

func TestForgotRateLimitsPerAddress(t *testing.T) {
	h := newTestHandler(&fakeService{})

	for i := 1; i <= forgotPerIP; i++ {
		body := fmt.Sprintf(`{"email":"user%d@example.com"}`, i)
		if rec := post(h, "/auth/password/forgot", body); rec.Code != http.StatusAccepted {
			t.Fatalf("request %d: status = %d, want 202", i, rec.Code)
		}
	}

	rec := post(h, "/auth/password/forgot", `{"email":"fresh@example.com"}`)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429 once the address limit is spent", rec.Code)
	}
}

func TestResetSuccessAnswersNoContent(t *testing.T) {
	rec := post(newTestHandler(&fakeService{}), "/auth/password/reset", `{"token":"t","new_password":"new-password-1"}`)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
}

func TestResetMapsErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		body       string
		wantStatus int
		wantCode   string
	}{
		{"invalid token", ErrInvalidResetToken, `{"token":"t","new_password":"new-password-1"}`, 401, "invalid_reset_token"},
		{"weak password", fmt.Errorf("%w: password must be at least 8 characters", auth.ErrInvalidInput), `{"token":"t","new_password":"x"}`, 400, "invalid_input"},
		{"storage failure", errors.New("db down"), `{"token":"t","new_password":"new-password-1"}`, 500, "internal_error"},
		{"unknown field", nil, `{"token":"t","new_password":"new-password-1","role":"admin"}`, 400, "invalid_body"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := post(newTestHandler(&fakeService{resetErr: tt.err}), "/auth/password/reset", tt.body)
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got := errorCode(t, rec); got != tt.wantCode {
				t.Errorf("code = %q, want %q", got, tt.wantCode)
			}
		})
	}
}

func TestResetRateLimitsPerAddress(t *testing.T) {
	svc := &fakeService{}
	h := newTestHandler(svc)

	for i := 1; i <= resetPerIP; i++ {
		if rec := post(h, "/auth/password/reset", `{"token":"t","new_password":"new-password-1"}`); rec.Code != http.StatusNoContent {
			t.Fatalf("request %d: status = %d, want 204", i, rec.Code)
		}
	}

	rec := post(h, "/auth/password/reset", `{"token":"t","new_password":"new-password-1"}`)
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429", rec.Code)
	}
	if svc.resetCalls != resetPerIP {
		t.Errorf("service called %d times, want %d", svc.resetCalls, resetPerIP)
	}
}

func TestRoutesAreMethodRestricted(t *testing.T) {
	h := newTestHandler(&fakeService{})

	for _, path := range []string{"/auth/password/forgot", "/auth/password/reset"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s: status = %d, want 405", path, rec.Code)
		}
	}
}
