package mail

import (
	"context"
	"log"
	"strings"
)

// LogMailer "delivers" a message by writing it to the application log.
//
// It exists so the whole password-reset flow can be exercised locally without a
// mail account, an API key or a network connection: copy the link from the log
// into the browser.
//
// DEVELOPMENT ONLY. The link contains a single-use reset token, so anyone who
// can read the log can take over the account. The configuration layer refuses
// to start the API with this driver when it is served over https.
type LogMailer struct {
	logger *log.Logger
}

// NewLogMailer returns a LogMailer that writes to logger, or to the standard
// logger when logger is nil. Passing a logger is mainly useful in tests.
func NewLogMailer(logger *log.Logger) *LogMailer {
	if logger == nil {
		logger = log.Default()
	}
	return &LogMailer{logger: logger}
}

// SendPasswordReset prints the reset link. The recipient is masked so the log
// does not become a list of user email addresses, but the link is printed in
// full because that is the whole point of this driver.
func (m *LogMailer) SendPasswordReset(_ context.Context, to, link string) error {
	m.logger.Printf("[mail:log] password reset for %s: %s (development only; do not use in production)", maskEmail(to), link)
	return nil
}

// SendEmailVerification prints the verification link, like SendPasswordReset.
func (m *LogMailer) SendEmailVerification(_ context.Context, to, link string) error {
	m.logger.Printf("[mail:log] email verification for %s: %s (development only; do not use in production)", maskEmail(to), link)
	return nil
}

// maskEmail hides most of the local part of an address so it can appear in
// logs: "alice@example.com" becomes "a***@example.com". Input that does not
// look like an address is fully masked rather than echoed.
func maskEmail(address string) string {
	at := strings.LastIndex(address, "@")
	if at < 0 {
		return "***"
	}

	local, domain := address[:at], address[at:]
	if local == "" {
		return "***" + domain
	}

	// Keep the first rune only, so a multi-byte character is not split.
	first := []rune(local)[0]
	return string(first) + "***" + domain
}
