package oauth

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func testSigner(secret string) *cookieSigner {
	return newCookieSigner([]byte(secret))
}

func TestStateCookieRoundTrip(t *testing.T) {
	signer := testSigner(strings.Repeat("k", 32))
	want := stateCookie{
		State:     "state-value",
		Verifier:  "verifier-value",
		ExpiresAt: time.Now().Add(time.Minute).Unix(),
	}

	encoded, err := signer.encode(want)
	if err != nil {
		t.Fatalf("encode returned error: %v", err)
	}

	got, err := signer.decode(encoded)
	if err != nil {
		t.Fatalf("decode returned error: %v", err)
	}
	if *got != want {
		t.Errorf("decoded = %+v, want %+v", *got, want)
	}
}

func TestStateCookieRejectsWrongSecret(t *testing.T) {
	value, err := testSigner(strings.Repeat("a", 32)).encode(stateCookie{
		State:     "s",
		Verifier:  "v",
		ExpiresAt: time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("encode returned error: %v", err)
	}

	if _, err := testSigner(strings.Repeat("b", 32)).decode(value); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("error = %v, want ErrInvalidState", err)
	}
}

func TestStateCookieRejectsExpired(t *testing.T) {
	signer := testSigner(strings.Repeat("k", 32))
	value, err := signer.encode(stateCookie{
		State:     "s",
		Verifier:  "v",
		ExpiresAt: time.Now().Add(-time.Second).Unix(),
	})
	if err != nil {
		t.Fatalf("encode returned error: %v", err)
	}

	if _, err := signer.decode(value); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("error = %v, want ErrInvalidState", err)
	}
}

func TestStateCookieRejectsMalformed(t *testing.T) {
	signer := testSigner(strings.Repeat("k", 32))
	valid, err := signer.encode(stateCookie{
		State:     "s",
		Verifier:  "v",
		ExpiresAt: time.Now().Add(time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("encode returned error: %v", err)
	}

	payload, signature, _ := strings.Cut(valid, ".")

	tests := map[string]string{
		"empty":              "",
		"no separator":       payload,
		"empty payload":      "." + signature,
		"empty signature":    payload + ".",
		"garbage payload":    "!!!." + signature,
		"flipped signature":  payload + "." + flipLastBase64Char(signature),
		"payload with extra": payload + ".extra." + signature,
	}

	for name, value := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := signer.decode(value); !errors.Is(err, ErrInvalidState) {
				t.Fatalf("error = %v, want ErrInvalidState", err)
			}
		})
	}
}

// A correctly signed cookie with missing fields is still rejected: the handler
// would otherwise compare against an empty state.
func TestStateCookieRejectsMissingFields(t *testing.T) {
	signer := testSigner(strings.Repeat("k", 32))

	for name, payload := range map[string]stateCookie{
		"no state":    {Verifier: "v", ExpiresAt: time.Now().Add(time.Minute).Unix()},
		"no verifier": {State: "s", ExpiresAt: time.Now().Add(time.Minute).Unix()},
	} {
		t.Run(name, func(t *testing.T) {
			value, err := signer.encode(payload)
			if err != nil {
				t.Fatalf("encode returned error: %v", err)
			}
			if _, err := signer.decode(value); !errors.Is(err, ErrInvalidState) {
				t.Fatalf("error = %v, want ErrInvalidState", err)
			}
		})
	}
}
