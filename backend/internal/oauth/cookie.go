package oauth

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	// CookieName is scoped to the Google routes rather than the whole site, so
	// it is only sent where it is needed.
	CookieName = "oauth_google_state"

	// cookiePath matches the mounted route group. A narrower path would stop the
	// browser from sending it to /callback.
	cookiePath = "/api/v1/auth/google"
)

// stateCookie is the payload signed into the cookie. It binds the CSRF state to
// the PKCE verifier that must be presented at the token endpoint.
//
// The value is signed, not encrypted. The verifier is useless without the
// authorization code, the cookie is HttpOnly, single-use and lives for minutes;
// AES-GCM is the upgrade if that ever stops being true.
type stateCookie struct {
	State    string `json:"state"`
	Verifier string `json:"verifier"`
	// ExpiresAt is a Unix timestamp in seconds.
	ExpiresAt int64 `json:"exp"`
}

// cookieSigner encodes and verifies the state cookie with HMAC-SHA256.
type cookieSigner struct {
	secret []byte
	now    func() time.Time
}

func newCookieSigner(secret []byte) *cookieSigner {
	return &cookieSigner{secret: secret, now: time.Now}
}

// encode returns base64url(payload) + "." + base64url(HMAC-SHA256(payload)).
func (s *cookieSigner) encode(value stateCookie) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("encode state cookie: %w", err)
	}

	payload := base64.RawURLEncoding.EncodeToString(raw)
	return payload + "." + s.sign(payload), nil
}

// decode verifies the signature and expiry and returns the payload. Any failure
// collapses to ErrInvalidState: the client learns only that the flow is no
// longer valid.
func (s *cookieSigner) decode(value string) (*stateCookie, error) {
	payload, signature, ok := strings.Cut(value, ".")
	if !ok || payload == "" || signature == "" {
		return nil, ErrInvalidState
	}

	// Constant-time comparison: a timing oracle on the MAC would let an attacker
	// forge a state/verifier pair one byte at a time.
	if subtle.ConstantTimeCompare([]byte(signature), []byte(s.sign(payload))) != 1 {
		return nil, ErrInvalidState
	}

	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return nil, ErrInvalidState
	}

	var parsed stateCookie
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, ErrInvalidState
	}
	if parsed.State == "" || parsed.Verifier == "" {
		return nil, ErrInvalidState
	}
	if s.now().Unix() >= parsed.ExpiresAt {
		return nil, ErrInvalidState
	}

	return &parsed, nil
}

func (s *cookieSigner) sign(payload string) string {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
