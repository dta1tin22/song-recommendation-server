package mail

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/http"
	netmail "net/mail"
	"net/textproto"
	"strings"

	"golang.org/x/oauth2"
)

// Both endpoints are fixed on purpose: they are never derived from user input or
// configuration, so the credentials can only ever be sent to Google.
const (
	gmailSendEndpoint  = "https://gmail.googleapis.com/gmail/v1/users/me/messages/send"
	gmailTokenEndpoint = "https://oauth2.googleapis.com/token"
)

// GmailCredentials is the OAuth client and the refresh token of the one account
// that sends mail, granted the gmail.send scope. It is unrelated to the client
// used for Google sign-in. ClientSecret and RefreshToken are private.
type GmailCredentials struct {
	ClientID     string
	ClientSecret string
	RefreshToken string
}

// GmailMailer sends email through the Gmail API (users.messages.send).
//
// Security notes: the request body contains the reset link (a credential), so
// credentials, request bodies and response bodies are never logged or returned
// in an error.
type GmailMailer struct {
	client   *http.Client
	tokens   oauth2.TokenSource
	endpoint string
	from     string
}

// NewGmailMailer returns a mailer that sends as from, which must be the
// authorised account or one of its verified "send as" aliases; Gmail replaces
// any other sender.
func NewGmailMailer(creds GmailCredentials, from string) *GmailMailer {
	return newGmailMailer(creds, from, gmailTokenEndpoint, gmailSendEndpoint)
}

func newGmailMailer(creds GmailCredentials, from, tokenURL, sendURL string) *GmailMailer {
	client := &http.Client{
		Timeout: httpTimeout,
		// Never follow redirects: both requests carry credentials.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	conf := &oauth2.Config{
		ClientID:     creds.ClientID,
		ClientSecret: creds.ClientSecret,
		Endpoint:     oauth2.Endpoint{TokenURL: tokenURL, AuthStyle: oauth2.AuthStyleInParams},
	}
	// The token source outlives any single send, so it gets its own context; the
	// client timeout bounds each refresh. It caches the access token until it
	// expires.
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, client)

	return &GmailMailer{
		client:   client,
		tokens:   conf.TokenSource(ctx, &oauth2.Token{RefreshToken: creds.RefreshToken}),
		endpoint: sendURL,
		from:     from,
	}
}

// SendPasswordReset delivers the reset link to a single recipient.
func (m *GmailMailer) SendPasswordReset(ctx context.Context, to, link string) error {
	return m.send(ctx, to, link, passwordResetMessage)
}

// SendEmailVerification delivers the verification link to a single recipient.
func (m *GmailMailer) SendEmailVerification(ctx context.Context, to, link string) error {
	return m.send(ctx, to, link, emailVerificationMessage)
}

func (m *GmailMailer) send(ctx context.Context, to, link string, render func(string) message) error {
	to = strings.TrimSpace(to)
	if to == "" {
		return errors.New("mail: recipient is required")
	}
	if strings.TrimSpace(link) == "" {
		return errors.New("mail: link is required")
	}

	raw, err := gmailMessage(m.from, to, render(link))
	if err != nil {
		return err
	}
	payload, err := json.Marshal(map[string]string{
		"raw": base64.URLEncoding.EncodeToString(raw),
	})
	if err != nil {
		return fmt.Errorf("mail: encode request: %w", err)
	}

	token, err := m.tokens.Token()
	if err != nil {
		return tokenError(err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.endpoint, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("mail: build request: %w", err)
	}
	token.SetAuthHeader(req)
	req.Header.Set("Content-Type", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("mail: send request: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("mail: provider returned status %d", resp.StatusCode)
	}
	return nil
}

// tokenError strips the response body that oauth2 puts in its error. The
// standard OAuth error code is kept for the cases an operator can act on, such
// as invalid_grant for an expired or revoked refresh token.
func tokenError(err error) error {
	var retrieve *oauth2.RetrieveError
	if !errors.As(err, &retrieve) || retrieve.Response == nil {
		return errors.New("mail: gmail token refresh failed")
	}

	switch retrieve.ErrorCode {
	case "invalid_grant", "invalid_client", "unauthorized_client":
		return fmt.Errorf("mail: gmail token refresh failed with status %d (%s)", retrieve.Response.StatusCode, retrieve.ErrorCode)
	}
	return fmt.Errorf("mail: gmail token refresh failed with status %d", retrieve.Response.StatusCode)
}

// gmailMessage builds the RFC 5322 message. Both addresses are re-serialised from
// their parsed form, so neither can inject a header.
func gmailMessage(from, to string, content message) ([]byte, error) {
	sender, err := netmail.ParseAddress(from)
	if err != nil {
		return nil, errors.New("mail: invalid sender address")
	}
	recipient, err := netmail.ParseAddress(to)
	if err != nil {
		return nil, errors.New("mail: invalid recipient address")
	}

	var body bytes.Buffer
	parts := multipart.NewWriter(&body)
	// Plain text first: clients show the last alternative they can render.
	for _, part := range []struct{ contentType, content string }{
		{"text/plain; charset=UTF-8", content.text},
		{"text/html; charset=UTF-8", content.html},
	} {
		w, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part.contentType},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, fmt.Errorf("mail: encode message: %w", err)
		}
		qp := quotedprintable.NewWriter(w)
		if _, err := io.WriteString(qp, part.content); err != nil {
			return nil, fmt.Errorf("mail: encode message: %w", err)
		}
		if err := qp.Close(); err != nil {
			return nil, fmt.Errorf("mail: encode message: %w", err)
		}
	}
	if err := parts.Close(); err != nil {
		return nil, fmt.Errorf("mail: encode message: %w", err)
	}

	var out bytes.Buffer
	fmt.Fprintf(&out, "From: %s\r\n", sender.String())
	fmt.Fprintf(&out, "To: %s\r\n", recipient.String())
	fmt.Fprintf(&out, "Subject: %s\r\n", mime.QEncoding.Encode("utf-8", content.subject))
	out.WriteString("MIME-Version: 1.0\r\n")
	fmt.Fprintf(&out, "Content-Type: multipart/alternative; boundary=%q\r\n\r\n", parts.Boundary())
	out.Write(body.Bytes())

	return out.Bytes(), nil
}
