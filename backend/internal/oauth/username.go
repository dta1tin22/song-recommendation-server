package oauth

import (
	"strconv"
	"strings"
)

const (
	// users.username is VARCHAR(100), and auth rejects names outside 3..100.
	maxUsernameLen = 100
	// Leave room for "-" plus a random suffix on collision retries.
	maxUsernameBaseLen = 90

	// 4 random bytes encode to 6 base64url characters.
	usernameSuffixBytes = 4
)

// generateUsername derives a valid local username from the email local part.
// Attempt 0 returns the plain base; later attempts append a random suffix so a
// users_username_key collision can be retried with a different value.
//
// The result always satisfies auth's username rules: 3..100 characters of
// letters, digits, '_', '-' and '.'.
func generateUsername(email string, attempt int) string {
	base := usernameBase(email)
	if attempt == 0 {
		return base
	}

	suffix, err := randomURLToken(usernameSuffixBytes)
	if err != nil {
		// crypto/rand should not fail; the attempt number still yields a
		// distinct candidate if it does.
		suffix = strconv.Itoa(attempt)
	}

	// base64url mixes cases; lower-case the whole name so a generated username
	// looks like the ones people choose, and so a retry differs only in its
	// suffix.
	return strings.ToLower(truncate(base, maxUsernameLen-len(suffix)-1) + "-" + suffix)
}

// usernameBase keeps only the characters the username validator accepts and
// guarantees the 3-character minimum.
func usernameBase(email string) string {
	local := email
	if at := strings.IndexByte(local, '@'); at >= 0 {
		local = local[:at]
	}
	local = strings.ToLower(local)

	var b strings.Builder
	for _, r := range local {
		// ASCII only: Google addresses are ASCII, and the validator's unicode
		// allowance buys nothing here.
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			b.WriteRune(r)
		}
	}

	base := strings.Trim(b.String(), ".-_")
	if base == "" {
		base = "user"
	}
	if len(base) < 3 {
		// "a@example.com" would otherwise produce a rejected 1-character name.
		base = "user" + base
	}

	return truncate(base, maxUsernameBaseLen)
}

// truncate cuts value to at most max bytes without leaving an invalid UTF-8
// tail. The current inputs are ASCII, but the helper keeps the column contract
// safe if that ever changes.
func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return strings.ToValidUTF8(value[:max], "")
}
