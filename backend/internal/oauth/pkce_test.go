package oauth

import (
	"net/url"
	"testing"
)

// RFC 7636 Appendix B: the canonical S256 example.
func TestCodeChallengeS256(t *testing.T) {
	const verifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	const want = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"

	if got := codeChallengeS256(verifier); got != want {
		t.Fatalf("codeChallengeS256 = %q, want %q", got, want)
	}
}

func TestRandomURLToken(t *testing.T) {
	first, err := randomURLToken(verifierBytes)
	if err != nil {
		t.Fatalf("randomURLToken returned error: %v", err)
	}
	second, err := randomURLToken(verifierBytes)
	if err != nil {
		t.Fatalf("randomURLToken returned error: %v", err)
	}

	// 32 bytes encode to 43 unpadded base64url characters, the verifier minimum.
	if len(first) != 43 {
		t.Errorf("token length = %d, want 43", len(first))
	}
	if first == second {
		t.Error("two generated tokens are identical")
	}
	for _, r := range first {
		valid := r == '-' || r == '_' ||
			(r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if !valid {
			t.Fatalf("token contains a non-base64url character: %q", r)
		}
	}
}

func TestGoogleProviderAuthURL(t *testing.T) {
	provider := NewGoogleProvider("client-id", "client-secret", "http://localhost:8080/api/v1/auth/google/callback")

	const state = "state-value"
	challenge := codeChallengeS256("verifier-value")
	raw := provider.AuthURL(state, challenge)

	u, err := url.Parse(raw)
	if err != nil {
		t.Fatalf("AuthURL is not a URL: %v", err)
	}
	if u.Host != "accounts.google.com" {
		t.Errorf("host = %q, want accounts.google.com", u.Host)
	}

	q := u.Query()
	checks := map[string]string{
		"client_id":             "client-id",
		"redirect_uri":          "http://localhost:8080/api/v1/auth/google/callback",
		"response_type":         "code",
		"scope":                 "openid email profile",
		"state":                 state,
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	}
	for key, want := range checks {
		if got := q.Get(key); got != want {
			t.Errorf("query %s = %q, want %q", key, got, want)
		}
	}

	// We never ask for offline access, because Google tokens are not stored.
	if q.Has("access_type") {
		t.Errorf("AuthURL requests access_type=%q", q.Get("access_type"))
	}
}
