package mail

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Compile-time proof that the production driver satisfies the interface.
var _ Mailer = (*HTTPMailer)(nil)

const (
	testAPIKey = "re_test-secret-key"
	testFrom   = "Songs <no-reply@example.com>"
	testLink   = "http://localhost:5173/reset-password?token=abc123&x=1"
)

// newTestMailer points an HTTPMailer at a fake provider instead of the network.
func newTestMailer(t *testing.T, handler http.HandlerFunc) *HTTPMailer {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	m := NewHTTPMailer(testAPIKey, testFrom)
	m.endpoint = srv.URL
	return m
}

func TestHTTPMailerSendsExpectedRequest(t *testing.T) {
	var (
		gotMethod, gotAuth, gotType string
		gotBody                     sendRequest
		calls                       int
	)

	m := newTestMailer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotMethod = r.Method
		gotAuth = r.Header.Get("Authorization")
		gotType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"id":"49a3999c-0ce1-4ea6-ab68-afcd6dc2e794"}`)
	})

	if err := m.SendPasswordReset(context.Background(), " alice@example.com ", testLink); err != nil {
		t.Fatalf("SendPasswordReset returned error: %v", err)
	}

	if calls != 1 {
		t.Fatalf("provider called %d times, want exactly 1", calls)
	}
	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotAuth != "Bearer "+testAPIKey {
		t.Errorf("Authorization = %q, want a bearer token", gotAuth)
	}
	if gotType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotType)
	}
	if gotBody.From != testFrom {
		t.Errorf("from = %q, want %q", gotBody.From, testFrom)
	}
	if len(gotBody.To) != 1 || gotBody.To[0] != "alice@example.com" {
		t.Errorf("to = %v, want the trimmed single recipient", gotBody.To)
	}
	if gotBody.Subject != passwordResetSubject {
		t.Errorf("subject = %q", gotBody.Subject)
	}
	if !strings.Contains(gotBody.Text, testLink) {
		t.Errorf("text part does not contain the raw link: %q", gotBody.Text)
	}
	// The HTML part carries the same link, with & escaped for the attribute.
	if !strings.Contains(gotBody.HTML, "token=abc123&amp;x=1") {
		t.Errorf("html part does not contain the escaped link: %q", gotBody.HTML)
	}
}

func TestHTTPMailerEscapesLinkInHTML(t *testing.T) {
	var gotBody sendRequest
	m := newTestMailer(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusOK)
	})

	hostile := `http://localhost/x"><script>alert(1)</script>`
	if err := m.SendPasswordReset(context.Background(), "alice@example.com", hostile); err != nil {
		t.Fatalf("SendPasswordReset returned error: %v", err)
	}

	if strings.Contains(gotBody.HTML, "<script>") {
		t.Errorf("html part contains an unescaped script tag: %q", gotBody.HTML)
	}
}

func TestHTTPMailerTreatsAny2xxAsSuccess(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusCreated, http.StatusAccepted} {
		m := newTestMailer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(status)
		})

		if err := m.SendPasswordReset(context.Background(), "alice@example.com", testLink); err != nil {
			t.Errorf("status %d: unexpected error: %v", status, err)
		}
	}
}

func TestHTTPMailerErrorsCarryStatusOnly(t *testing.T) {
	statuses := []int{
		http.StatusUnauthorized,
		http.StatusForbidden,
		http.StatusUnprocessableEntity,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		// Redirects are not followed, so they surface as a failure.
		http.StatusFound,
	}

	for _, status := range statuses {
		m := newTestMailer(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "http://127.0.0.1:1/never")
			w.WriteHeader(status)
			// A body that echoes secrets must never reach the error value.
			_, _ = io.WriteString(w, `{"message":"bad key `+testAPIKey+` for `+testLink+`"}`)
		})

		err := m.SendPasswordReset(context.Background(), "alice@example.com", testLink)
		if err == nil {
			t.Errorf("status %d: expected an error", status)
			continue
		}
		if !strings.Contains(err.Error(), "status") {
			t.Errorf("status %d: error %q does not mention the status", status, err)
		}
		for _, secret := range []string{testAPIKey, "token=abc123", "alice@example.com"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("status %d: error leaked %q: %q", status, secret, err)
			}
		}
	}
}

func TestHTTPMailerDoesNotFollowRedirects(t *testing.T) {
	var targetHit bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		targetHit = true
	}))
	t.Cleanup(target.Close)

	m := newTestMailer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	})

	if err := m.SendPasswordReset(context.Background(), "alice@example.com", testLink); err == nil {
		t.Fatal("expected an error for a redirect response")
	}
	if targetHit {
		t.Error("the mailer followed a redirect and re-sent the request")
	}
}

func TestHTTPMailerHonoursContextCancellation(t *testing.T) {
	release := make(chan struct{})
	m := newTestMailer(t, func(http.ResponseWriter, *http.Request) {
		<-release
	})
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	if err := m.SendPasswordReset(ctx, "alice@example.com", testLink); err == nil {
		t.Fatal("expected an error when the context expires")
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("returned after %s, want it to stop near the context deadline", elapsed)
	}
}

func TestHTTPMailerRejectsMissingInput(t *testing.T) {
	m := newTestMailer(t, func(http.ResponseWriter, *http.Request) {
		t.Error("provider must not be called for invalid input")
	})

	if err := m.SendPasswordReset(context.Background(), "  ", testLink); err == nil {
		t.Error("expected an error for an empty recipient")
	}
	if err := m.SendPasswordReset(context.Background(), "alice@example.com", " "); err == nil {
		t.Error("expected an error for an empty link")
	}
}

func TestNewHTTPMailerUsesFixedProviderEndpoint(t *testing.T) {
	m := NewHTTPMailer(testAPIKey, testFrom)
	if m.endpoint != "https://api.resend.com/emails" {
		t.Errorf("endpoint = %q, want the fixed Resend endpoint", m.endpoint)
	}
	if m.client.Timeout <= 0 {
		t.Error("client has no timeout")
	}
}
