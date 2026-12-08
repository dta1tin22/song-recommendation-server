package emailverify

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/auth"

	"github.com/go-chi/chi/v5"
)

type fakeService struct{ err error }

func (f *fakeService) Resend(context.Context, string) error         { return f.err }
func (f *fakeService) Verify(context.Context, string, string) error { return f.err }

func post(h *Handler, path, body string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	h.Routes(r)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
	return rec
}

func TestHandlerStatusCodes(t *testing.T) {
	tests := []struct {
		name, path, body string
		err              error
		status           int
		code             string
	}{
		{"verified", "/email/verify", `{"token":"t","password":"p"}`, nil, 204, ""},
		{"wrong password", "/email/verify", `{"token":"t","password":"p"}`, auth.ErrInvalidCredentials, 401, "invalid_credentials"},
		{"bad link", "/email/verify", `{"token":"t","password":"p"}`, ErrInvalidToken, 401, "invalid_verification_token"},
		{"resend accepted", "/email/resend", `{"username":"alice"}`, nil, 202, ""},
		{"unknown field", "/email/resend", `{"email":"a@example.com"}`, nil, 400, "invalid_body"},
		{"storage failure", "/email/resend", `{"username":"alice"}`, errors.New("boom"), 500, "internal_error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := post(NewHandler(&fakeService{err: tt.err}), tt.path, tt.body)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tt.status, rec.Body)
			}
			if tt.code != "" && !strings.Contains(rec.Body.String(), `"`+tt.code+`"`) {
				t.Errorf("body = %s, want code %q", rec.Body, tt.code)
			}
		})
	}
}

func TestResendIsRateLimitedPerIdentifier(t *testing.T) {
	h := NewHandler(&fakeService{})
	for i := 0; i < resendPerIdentifier; i++ {
		post(h, "/email/resend", `{"username":"alice"}`)
	}
	if rec := post(h, "/email/resend", `{"username":" ALICE "}`); rec.Code != http.StatusTooManyRequests {
		t.Errorf("status = %d, want 429", rec.Code)
	}
}
