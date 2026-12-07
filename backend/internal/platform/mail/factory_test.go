package mail

import "testing"

func TestNewSelectsDriver(t *testing.T) {
	logMailer, err := New(DriverLog, "", "")
	if err != nil {
		t.Fatalf("New(log) returned error: %v", err)
	}
	if _, ok := logMailer.(*LogMailer); !ok {
		t.Errorf("New(log) = %T, want *LogMailer", logMailer)
	}

	httpMailer, err := New(DriverHTTP, "re_key", "no-reply@example.com")
	if err != nil {
		t.Fatalf("New(http) returned error: %v", err)
	}
	if _, ok := httpMailer.(*HTTPMailer); !ok {
		t.Errorf("New(http) = %T, want *HTTPMailer", httpMailer)
	}
}

func TestNewRejectsBadInput(t *testing.T) {
	tests := []struct {
		name               string
		driver, key, from_ string
	}{
		{"unknown driver", "smtp", "k", "a@example.com"},
		{"empty driver", "", "k", "a@example.com"},
		{"http without key", DriverHTTP, "", "a@example.com"},
		{"http without sender", DriverHTTP, "k", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if m, err := New(tt.driver, tt.key, tt.from_); err == nil {
				t.Fatalf("New accepted invalid input and returned %T", m)
			}
		})
	}
}
