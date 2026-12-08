// Package mail delivers transactional email (password-reset and email
// verification links). It is a leaf package: it must never import a feature package, so the
// feature that needs a mail depends on the Mailer interface and nothing else.
package mail

import "context"

// Mailer sends the messages the API needs to deliver outside the browser.
//
// The interface is deliberately narrow and message-shaped (not a generic
// "send raw email" method) so that every implementation owns its own subject
// and body, and so a feature service can be tested with a tiny fake.
type Mailer interface {
	// SendPasswordReset delivers a password-reset link to the given address.
	//
	// link is the complete URL the user will open. It carries a single-use
	// secret, so implementations must treat it as a credential: never log it
	// outside the development-only LogMailer, and never include it in an
	// error value.
	SendPasswordReset(ctx context.Context, to, link string) error

	// SendEmailVerification delivers the link that confirms a new account's
	// address. The same secrecy rules apply to link.
	SendEmailVerification(ctx context.Context, to, link string) error
}
