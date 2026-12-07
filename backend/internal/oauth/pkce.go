package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
)

const (
	// 32 bytes of entropy encodes to the 43 characters RFC 7636 requires as the
	// minimum verifier length, with no padding.
	verifierBytes = 32

	// The state is a bearer value until it is compared; give it the same
	// entropy as the verifier.
	stateBytes = 32
)

// randomURLToken returns nBytes of crypto/rand entropy as unpadded base64url.
// crypto/rand failing is a platform-level problem, so the error is returned and
// the caller fails closed.
func randomURLToken(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate random token: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// codeChallengeS256 derives the PKCE challenge: base64url(SHA-256(verifier))
// with no padding, matching the S256 method Google requires.
func codeChallengeS256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
