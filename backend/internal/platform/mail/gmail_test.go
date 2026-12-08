package mail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	netmail "net/mail"
	"strings"
	"testing"
	"time"
)

// Compile-time proof that the production driver satisfies the interface.
var _ Mailer = (*GmailMailer)(nil)

const (
	testFrom = "Songs <no-reply@example.com>"
	testLink = "http://localhost:5173/reset-password?token=abc123&x=1"
)

var testGmailCreds = GmailCredentials{
	ClientID:     "gmail-client-id",
	ClientSecret: "gmail-client-secret",
	RefreshToken: "gmail-refresh-token",
}

// newTestGmailMailer points both Google endpoints at a fake server.
func newTestGmailMailer(t *testing.T, token, send http.HandlerFunc) *GmailMailer {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/token", token)
	mux.HandleFunc("/send", send)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return newGmailMailer(testGmailCreds, testFrom, srv.URL+"/token", srv.URL+"/send")
}

func issueToken(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"access_token":"access-1","token_type":"Bearer","expires_in":3600}`)
}

func TestGmailMailerSendsExpectedMessage(t *testing.T) {
	var (
		tokenCalls, sendCalls int
		gotAuth               string
		gotRaw                string
	)

	m := newTestGmailMailer(t,
		func(w http.ResponseWriter, r *http.Request) {
			tokenCalls++
			if got := r.PostFormValue("grant_type"); got != "refresh_token" {
				t.Errorf("grant_type = %q", got)
			}
			if got := r.PostFormValue("refresh_token"); got != testGmailCreds.RefreshToken {
				t.Errorf("refresh_token = %q", got)
			}
			issueToken(w, r)
		},
		func(w http.ResponseWriter, r *http.Request) {
			sendCalls++
			gotAuth = r.Header.Get("Authorization")
			var body struct {
				Raw string `json:"raw"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode request body: %v", err)
			}
			gotRaw = body.Raw
		},
	)

	for range 2 {
		if err := m.SendPasswordReset(context.Background(), " alice@example.com ", testLink); err != nil {
			t.Fatalf("SendPasswordReset returned error: %v", err)
		}
	}

	if tokenCalls != 1 || sendCalls != 2 {
		t.Errorf("token calls = %d, send calls = %d, want 1 and 2", tokenCalls, sendCalls)
	}
	if gotAuth != "Bearer access-1" {
		t.Errorf("Authorization = %q", gotAuth)
	}

	raw, err := base64.URLEncoding.DecodeString(gotRaw)
	if err != nil {
		t.Fatalf("raw is not base64url: %v", err)
	}
	msg, err := netmail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("raw is not a mail message: %v", err)
	}
	if got := msg.Header.Get("From"); got != `"Songs" <no-reply@example.com>` {
		t.Errorf("From = %q", got)
	}
	if got := msg.Header.Get("To"); got != "<alice@example.com>" {
		t.Errorf("To = %q", got)
	}
	if got := msg.Header.Get("Subject"); got != passwordResetSubject {
		t.Errorf("Subject = %q", got)
	}

	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("parse Content-Type: %v", err)
	}
	// multipart.Reader decodes quoted-printable parts itself.
	reader := multipart.NewReader(msg.Body, params["boundary"])
	var parts []string
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("read part: %v", err)
		}
		content, err := io.ReadAll(part)
		if err != nil {
			t.Fatalf("read part body: %v", err)
		}
		parts = append(parts, string(content))
	}
	if len(parts) != 2 {
		t.Fatalf("message has %d parts, want 2", len(parts))
	}
	if !strings.Contains(parts[0], testLink) {
		t.Errorf("text part does not contain the link: %q", parts[0])
	}
	if !strings.Contains(parts[1], "token=abc123&amp;x=1") {
		t.Errorf("html part does not contain the escaped link: %q", parts[1])
	}
}

func TestGmailMailerRejectsHeaderInjection(t *testing.T) {
	unreachable := func(http.ResponseWriter, *http.Request) {
		t.Error("Google was called for an invalid recipient")
	}
	m := newTestGmailMailer(t, unreachable, unreachable)

	err := m.SendPasswordReset(context.Background(), "alice@example.com\r\nBcc: eve@example.com", testLink)
	if err == nil {
		t.Fatal("SendPasswordReset accepted a recipient containing a header")
	}
}

func TestGmailMailerErrorsDoNotLeak(t *testing.T) {
	const providerBody = "provider-detail"

	tests := []struct {
		name        string
		token, send http.HandlerFunc
		want        string
	}{
		{
			name: "expired refresh token",
			token: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, `{"error":"invalid_grant","error_description":"`+providerBody+`"}`)
			},
			send: func(http.ResponseWriter, *http.Request) { t.Error("sent without a token") },
			want: "status 400 (invalid_grant)",
		},
		{
			name:  "send refused",
			token: issueToken,
			send: func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusForbidden)
				_, _ = io.WriteString(w, providerBody)
			},
			want: "status 403",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestGmailMailer(t, tt.token, tt.send)

			err := m.SendPasswordReset(context.Background(), "alice@example.com", testLink)
			if err == nil {
				t.Fatal("SendPasswordReset returned no error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %q, want it to mention %q", err, tt.want)
			}
			for _, secret := range []string{providerBody, "abc123", testGmailCreds.ClientSecret, testGmailCreds.RefreshToken, "access-1"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("error leaked %q: %q", secret, err)
				}
			}
		})
	}
}

func TestGmailMailerDoesNotFollowRedirects(t *testing.T) {
	var targetHit bool
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		targetHit = true
	}))
	t.Cleanup(target.Close)

	m := newTestGmailMailer(t, issueToken, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	})

	if err := m.SendPasswordReset(context.Background(), "alice@example.com", testLink); err == nil {
		t.Fatal("expected an error for a redirect response")
	}
	if targetHit {
		t.Error("the mailer followed a redirect and re-sent the request")
	}
}

func TestGmailMailerHonoursContextCancellation(t *testing.T) {
	release := make(chan struct{})
	m := newTestGmailMailer(t, issueToken, func(http.ResponseWriter, *http.Request) {
		<-release
	})
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	if err := m.SendPasswordReset(ctx, "alice@example.com", testLink); err == nil {
		t.Fatal("expected an error when the context expires")
	}
}

func TestGmailMailerRejectsMissingInput(t *testing.T) {
	unreachable := func(http.ResponseWriter, *http.Request) {
		t.Error("Google must not be called for invalid input")
	}
	m := newTestGmailMailer(t, unreachable, unreachable)

	if err := m.SendPasswordReset(context.Background(), "  ", testLink); err == nil {
		t.Error("expected an error for an empty recipient")
	}
	if err := m.SendPasswordReset(context.Background(), "alice@example.com", " "); err == nil {
		t.Error("expected an error for an empty link")
	}
}

func TestPasswordResetHTMLEscapesLink(t *testing.T) {
	got := passwordResetHTML(`http://localhost/x"><script>alert(1)</script>`)
	if strings.Contains(got, "<script>") {
		t.Errorf("html part contains an unescaped script tag: %q", got)
	}
}

func TestNewGmailMailerUsesFixedEndpoints(t *testing.T) {
	m := NewGmailMailer(testGmailCreds, testFrom)
	if m.endpoint != "https://gmail.googleapis.com/gmail/v1/users/me/messages/send" {
		t.Errorf("endpoint = %q", m.endpoint)
	}
	if m.client.Timeout <= 0 {
		t.Error("client has no timeout")
	}
}

func TestGmailMailerSendsVerificationMessage(t *testing.T) {
	var gotRaw string
	m := newTestGmailMailer(t, issueToken, func(_ http.ResponseWriter, r *http.Request) {
		var body struct {
			Raw string `json:"raw"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotRaw = body.Raw
	})

	if err := m.SendEmailVerification(context.Background(), "alice@example.com", testLink); err != nil {
		t.Fatalf("SendEmailVerification: %v", err)
	}

	raw, err := base64.URLEncoding.DecodeString(gotRaw)
	if err != nil {
		t.Fatalf("raw is not base64url: %v", err)
	}
	if !strings.Contains(string(raw), "Subject: "+emailVerificationSubject) {
		t.Errorf("message has the wrong subject: %s", raw)
	}
}
