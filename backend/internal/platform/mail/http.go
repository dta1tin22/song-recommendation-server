package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	// resendEndpoint is fixed on purpose: it is never derived from user input or
	// configuration, so the API key can only ever be sent to the provider.
	resendEndpoint = "https://api.resend.com/emails"

	// httpTimeout bounds one delivery attempt. A provider that hangs must not
	// pin a goroutine for the lifetime of the process.
	httpTimeout = 10 * time.Second

	// maxDrainBytes caps how much of a response body is read and discarded so the
	// connection can be reused without trusting the provider's body size.
	maxDrainBytes = 64 << 10

	passwordResetSubject = "Reset your password"
)

// HTTPMailer sends email through the Resend HTTP API (POST /emails).
//
// Security notes:
//   - The API key travels only in the Authorization header and is never logged
//     or placed in an error.
//   - The request body contains the reset link (a credential), so neither the
//     request nor the response body is ever logged or returned in an error.
//     Failures expose the HTTP status code only.
type HTTPMailer struct {
	client   *http.Client
	endpoint string
	apiKey   string
	from     string
}

// NewHTTPMailer returns a mailer that sends from the given address, which may be
// a bare address or the "Name <address>" form Resend accepts.
func NewHTTPMailer(apiKey, from string) *HTTPMailer {
	return &HTTPMailer{
		client: &http.Client{
			Timeout: httpTimeout,
			// Never follow redirects: the request carries a bearer token and a
			// reset link, and the provider has no reason to redirect a POST.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		endpoint: resendEndpoint,
		apiKey:   apiKey,
		from:     from,
	}
}

// sendRequest is the subset of Resend's request body this mailer uses.
type sendRequest struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	HTML    string   `json:"html"`
	Text    string   `json:"text"`
}

// SendPasswordReset delivers the reset link to a single recipient.
//
// Any 2xx answer counts as success. Everything else, including a redirect, is an
// error that carries the status code and nothing from the response body.
func (m *HTTPMailer) SendPasswordReset(ctx context.Context, to, link string) error {
	to = strings.TrimSpace(to)
	if to == "" {
		return errors.New("mail: recipient is required")
	}
	if strings.TrimSpace(link) == "" {
		return errors.New("mail: reset link is required")
	}

	payload, err := json.Marshal(sendRequest{
		From:    m.from,
		To:      []string{to},
		Subject: passwordResetSubject,
		HTML:    passwordResetHTML(link),
		Text:    passwordResetText(link),
	})
	if err != nil {
		return fmt.Errorf("mail: encode request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("mail: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+m.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		// A transport error names the endpoint but never the headers or body.
		return fmt.Errorf("mail: send request: %w", err)
	}
	defer resp.Body.Close()

	// Drain a bounded amount so the connection can be reused; the content is
	// deliberately discarded.
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("mail: provider returned status %d", resp.StatusCode)
	}
	return nil
}

// passwordResetHTML renders the HTML part. The link is escaped before it is
// placed in the markup so a crafted value cannot break out of the attribute.
func passwordResetHTML(link string) string {
	escaped := html.EscapeString(link)

	return `<p>We received a request to reset your password.</p>` +
		`<p><a href="` + escaped + `">Choose a new password</a></p>` +
		`<p>If the button does not work, copy this address into your browser:<br>` + escaped + `</p>` +
		`<p>The link can be used once and expires soon. If you did not ask for this, you can ignore this email.</p>`
}

// passwordResetText is the plain-text alternative for clients that do not render
// HTML.
func passwordResetText(link string) string {
	return "We received a request to reset your password.\n\n" +
		"Choose a new password: " + link + "\n\n" +
		"The link can be used once and expires soon. If you did not ask for this, you can ignore this email.\n"
}
