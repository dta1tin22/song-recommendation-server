package timezone_test

import (
	"testing"
	"time"

	"github.com/dta1tin22/song-recommendation-server/backend/internal/platform/timezone"
)

// Configure mutates the process-global time.Local, so every assertion here is
// about the single zone the API is pinned to.
func TestConfigurePinsUTCPlusSeven(t *testing.T) {
	original := time.Local
	t.Cleanup(func() { time.Local = original })

	if err := timezone.Configure(); err != nil {
		t.Fatalf("Configure: %v", err)
	}

	if got := time.Local.String(); got != "Asia/Jakarta" {
		t.Fatalf("time.Local = %q, want Asia/Jakarta", got)
	}

	// 2026-12-01T17:30:00Z is already 2026-12-02 in UTC+7.
	instant := time.Date(2026, 12, 1, 17, 30, 0, 0, time.UTC)
	if got := instant.In(time.Local).Format(time.RFC3339); got != "2026-12-02T00:30:00+07:00" {
		t.Fatalf("rendered %s, want 2026-12-02T00:30:00+07:00", got)
	}

	if _, offset := time.Now().Zone(); offset != 7*60*60 {
		t.Fatalf("time.Local offset = %d seconds, want %d", offset, 7*60*60)
	}
}
