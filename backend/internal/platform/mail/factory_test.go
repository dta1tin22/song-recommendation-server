package mail

import "testing"

func TestNewSelectsDriver(t *testing.T) {
	logMailer, err := New(DriverLog, "", GmailCredentials{})
	if err != nil {
		t.Fatalf("New(log) returned error: %v", err)
	}
	if _, ok := logMailer.(*LogMailer); !ok {
		t.Errorf("New(log) = %T, want *LogMailer", logMailer)
	}

	gmailMailer, err := New(DriverGmail, "no-reply@example.com", testGmailCreds)
	if err != nil {
		t.Fatalf("New(gmail) returned error: %v", err)
	}
	if _, ok := gmailMailer.(*GmailMailer); !ok {
		t.Errorf("New(gmail) = %T, want *GmailMailer", gmailMailer)
	}
}

func TestNewRejectsBadInput(t *testing.T) {
	tests := []struct {
		name          string
		driver, from_ string
		creds         GmailCredentials
	}{
		{"unknown driver", "smtp", "a@example.com", testGmailCreds},
		{"removed http driver", "http", "a@example.com", testGmailCreds},
		{"empty driver", "", "a@example.com", testGmailCreds},
		{"gmail without credentials", DriverGmail, "a@example.com", GmailCredentials{}},
		{"gmail without sender", DriverGmail, "", testGmailCreds},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if m, err := New(tt.driver, tt.from_, tt.creds); err == nil {
				t.Fatalf("New accepted invalid input and returned %T", m)
			}
		})
	}
}
