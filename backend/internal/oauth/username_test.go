package oauth

import (
	"strings"
	"testing"
)

func TestUsernameBaseSanitizes(t *testing.T) {
	tests := []struct {
		name  string
		email string
		want  string
	}{
		{"plain local part", "alice@example.com", "alice"},
		{"lower-cases", "Alice.Smith@example.com", "alice.smith"},
		{"strips plus addressing", "alice+tag@example.com", "alicetag"},
		{"replaces invalid characters", "a b/c\\d@example.com", "abcd"},
		{"trims separators", "..alice..@example.com", "alice"},
		{"pads short local part", "a@example.com", "usera"},
		{"falls back when nothing survives", "日本語@example.com", "user"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := usernameBase(tt.email); got != tt.want {
				t.Errorf("usernameBase(%q) = %q, want %q", tt.email, got, tt.want)
			}
		})
	}
}

func TestUsernameBaseTruncates(t *testing.T) {
	local := strings.Repeat("a", maxUsernameBaseLen+20)
	got := usernameBase(local + "@example.com")

	if len(got) != maxUsernameBaseLen {
		t.Fatalf("len(usernameBase) = %d, want %d", len(got), maxUsernameBaseLen)
	}
	if strings.Contains(got, "@") {
		t.Error("username still contains the @ separator")
	}
}

func TestGenerateUsernameIsAlwaysValid(t *testing.T) {
	// The shape a Google address can take, plus the awkward short case.
	emails := []string{
		"alice@example.com",
		"a@example.com",
		"first.last@example.com",
		strings.Repeat("x", 200) + "@example.com",
	}

	for _, email := range emails {
		for attempt := 0; attempt < maxUsernameAttempts; attempt++ {
			username := generateUsername(email, attempt)

			if n := len(username); n < 3 || n > 100 {
				t.Errorf("generateUsername(%q, %d) length = %d, want 3..100", email, attempt, n)
			}
			for _, r := range username {
				valid := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.'
				if !valid {
					t.Fatalf("generateUsername(%q, %d) = %q contains %q", email, attempt, username, r)
				}
			}
		}
	}
}

func TestGenerateUsernameRetriesDiffer(t *testing.T) {
	first := generateUsername("alice@example.com", 0)
	// Attempts after 0 carry a random suffix. Compare several to avoid a
	// 1-in-a-trillion false failure from a hash collision in the test itself.
	for attempt := 1; attempt < maxUsernameAttempts; attempt++ {
		retry := generateUsername("alice@example.com", attempt)
		if retry == first {
			t.Fatalf("attempt %d reused the original username %q", attempt, first)
		}
		if !strings.HasPrefix(retry, first+"-") {
			t.Errorf("attempt %d = %q, want it prefixed with %q", attempt, retry, first+"-")
		}
	}
}

func TestGenerateUsernameTruncatesAroundSuffix(t *testing.T) {
	// A base at the cap plus a suffix must still fit the column and keep the
	// suffix intact so a retry actually differs.
	email := strings.Repeat("a", maxUsernameBaseLen) + "@example.com"
	username := generateUsername(email, 1)

	if len(username) > 100 {
		t.Fatalf("len = %d, want <= 100", len(username))
	}
	if !strings.Contains(username[maxUsernameBaseLen-1:], "-") {
		t.Errorf("username %q lost the retry suffix", username)
	}
}
