package mail

import (
	"html"
	"time"
)

const (
	// httpTimeout bounds one request to the provider. A provider that hangs must
	// not pin a goroutine for the lifetime of the process.
	httpTimeout = 10 * time.Second

	// maxDrainBytes caps how much of a response body is read and discarded so the
	// connection can be reused without trusting the provider's body size.
	maxDrainBytes = 64 << 10

	passwordResetSubject     = "Reset your password"
	emailVerificationSubject = "Verify your email"
)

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

// message is one rendered email.
type message struct {
	subject, text, html string
}

func passwordResetMessage(link string) message {
	return message{passwordResetSubject, passwordResetText(link), passwordResetHTML(link)}
}

func emailVerificationMessage(link string) message {
	escaped := html.EscapeString(link)

	return message{
		subject: emailVerificationSubject,
		text: "Confirm this email address to finish creating your account.\n\n" +
			"Verify your email: " + link + "\n\n" +
			"You will be asked for the password you chose. The link expires in 24 hours. " +
			"If you did not sign up, ignore this email.\n",
		html: `<p>Confirm this email address to finish creating your account.</p>` +
			`<p><a href="` + escaped + `">Verify your email</a></p>` +
			`<p>If the button does not work, copy this address into your browser:<br>` + escaped + `</p>` +
			`<p>You will be asked for the password you chose. The link expires in 24 hours. ` +
			`If you did not sign up, ignore this email.</p>`,
	}
}
