package mail

import (
	"fmt"
	"log"
)

// Driver names. They must match the MAIL_DRIVER values the config package
// accepts; config validates the value, New only dispatches on it. They are
// repeated here instead of imported so this package stays free of any
// dependency on configuration.
const (
	DriverLog   = "log"
	DriverGmail = "gmail"
)

// New builds the Mailer for a driver name. from and gmail are used only by the
// gmail driver. An unknown driver is an error, never a silent fallback to
// logging, so a misconfiguration cannot quietly leak reset links into the log.
func New(driver, from string, gmail GmailCredentials) (Mailer, error) {
	switch driver {
	case DriverLog:
		return NewLogMailer(log.Default()), nil
	case DriverGmail:
		if gmail.ClientID == "" || gmail.ClientSecret == "" || gmail.RefreshToken == "" || from == "" {
			return nil, fmt.Errorf("mail: driver %q requires OAuth credentials and a sender address", driver)
		}
		return NewGmailMailer(gmail, from), nil
	default:
		return nil, fmt.Errorf("mail: unknown driver %q", driver)
	}
}
