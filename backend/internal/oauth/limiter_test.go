package oauth

import (
	"testing"
	"time"
)

func TestRateLimiterAllowsUpToLimit(t *testing.T) {
	limiter := newRateLimiter(3)

	for i := 0; i < 3; i++ {
		if !limiter.allow("203.0.113.7") {
			t.Fatalf("request %d was denied inside the limit", i)
		}
	}
	if limiter.allow("203.0.113.7") {
		t.Fatal("request past the limit was allowed")
	}
}

func TestRateLimiterIsPerClient(t *testing.T) {
	limiter := newRateLimiter(1)

	if !limiter.allow("203.0.113.7") {
		t.Fatal("first client was denied")
	}
	if !limiter.allow("198.51.100.9") {
		t.Fatal("a second client inherited the first client's budget")
	}
}

func TestRateLimiterResetsAfterWindow(t *testing.T) {
	limiter := newRateLimiter(1)
	base := time.Now()
	limiter.now = func() time.Time { return base }

	if !limiter.allow("203.0.113.7") {
		t.Fatal("first request was denied")
	}
	if limiter.allow("203.0.113.7") {
		t.Fatal("second request inside the window was allowed")
	}

	limiter.now = func() time.Time { return base.Add(limiter.window + time.Second) }
	if !limiter.allow("203.0.113.7") {
		t.Fatal("request after the window was still denied")
	}
}

func TestRateLimiterSweepsExpiredEntries(t *testing.T) {
	limiter := newRateLimiter(1)
	base := time.Now()
	limiter.now = func() time.Time { return base }

	limiter.allow("203.0.113.7")

	// Let a whole window pass, then hit the limiter with a new client so the
	// sweep runs.
	limiter.now = func() time.Time { return base.Add(2 * limiter.window) }
	limiter.allow("198.51.100.9")

	limiter.mu.Lock()
	size := len(limiter.entries)
	limiter.mu.Unlock()

	if size != 1 {
		t.Errorf("entries = %d, want 1 (the expired client swept)", size)
	}
}
