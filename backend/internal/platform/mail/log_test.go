package mail

import (
	"bytes"
	"context"
	"log"
	"strings"
	"testing"
)

// Compile-time proof that the development driver satisfies the interface.
var _ Mailer = (*LogMailer)(nil)

func TestLogMailerPrintsLinkAndMasksRecipient(t *testing.T) {
	var buf bytes.Buffer
	mailer := NewLogMailer(log.New(&buf, "", 0))

	const link = "http://localhost:5173/reset-password?token=abc123"
	if err := mailer.SendPasswordReset(context.Background(), "alice@example.com", link); err != nil {
		t.Fatalf("SendPasswordReset returned error: %v", err)
	}

	out := buf.String()
	if !strings.Contains(out, link) {
		t.Errorf("log %q does not contain the reset link", out)
	}
	if !strings.Contains(out, "a***@example.com") {
		t.Errorf("log %q does not contain the masked recipient", out)
	}
	if strings.Contains(out, "alice@") {
		t.Errorf("log %q leaked the full recipient address", out)
	}
}

func TestNewLogMailerAcceptsNilLogger(t *testing.T) {
	if NewLogMailer(nil) == nil {
		t.Fatal("NewLogMailer(nil) returned nil")
	}
}

func TestMaskEmail(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"alice@example.com", "a***@example.com"},
		{"a@example.com", "a***@example.com"},
		{"first.last+tag@sub.example.com", "f***@sub.example.com"},
		{"@example.com", "***@example.com"},
		{"not-an-email", "***"},
		{"", "***"},
		// A multi-byte first character must not be cut in half.
		{"émile@example.com", "é***@example.com"},
	}

	for _, tt := range tests {
		if got := maskEmail(tt.in); got != tt.want {
			t.Errorf("maskEmail(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
