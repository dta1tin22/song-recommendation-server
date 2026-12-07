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
	DriverLog  = "log"
	DriverHTTP = "http"
)

// New builds the Mailer for a driver name. apiKey and from are used only by the
// http driver. An unknown driver is an error, never a silent fallback to
// logging, so a misconfiguration cannot quietly leak reset links into the log.
func New(driver, apiKey, from string) (Mailer, error) {
	switch driver {
	case DriverLog:
		return NewLogMailer(log.Default()), nil
	case DriverHTTP:
		if apiKey == "" || from == "" {
			return nil, fmt.Errorf("mail: driver %q requires an API key and a sender address", driver)
		}
		return NewHTTPMailer(apiKey, from), nil
	default:
		return nil, fmt.Errorf("mail: unknown driver %q", driver)
	}
}
