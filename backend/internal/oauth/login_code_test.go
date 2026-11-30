package oauth

import (
	"context"
	"testing"
	"time"
)

func TestLoginCodeSingleUse(t *testing.T) {
	store := NewMemoryLoginCodeStore(LoginCodeTTL)
	ctx := context.Background()

	code, err := store.Put(ctx, 42)
	if err != nil {
		t.Fatalf("Put returned error: %v", err)
	}
	if code == "" {
		t.Fatal("Put returned an empty code")
	}

	userID, ok := store.Take(ctx, code)
	if !ok {
		t.Fatal("Take did not find a code that was just stored")
	}
	if userID != 42 {
		t.Errorf("userID = %d, want 42", userID)
	}

	if _, ok := store.Take(ctx, code); ok {
		t.Error("Take returned the same code twice")
	}
}

func TestLoginCodeUnknown(t *testing.T) {
	store := NewMemoryLoginCodeStore(LoginCodeTTL)

	if _, ok := store.Take(context.Background(), "not-a-code"); ok {
		t.Error("Take accepted an unknown code")
	}
	if _, ok := store.Take(context.Background(), ""); ok {
		t.Error("Take accepted an empty code")
	}
}

func TestLoginCodeExpires(t *testing.T) {
	store := NewMemoryLoginCodeStore(LoginCodeTTL)
	ctx := context.Background()

	base := time.Now()
	store.now = func() time.Time { return base }

	code, err := store.Put(ctx, 7)
	if err != nil {
		t.Fatalf("Put returned error: %v", err)
	}

	// Just inside the TTL.
	store.now = func() time.Time { return base.Add(LoginCodeTTL - time.Second) }
	if _, ok := store.Take(ctx, code); !ok {
		t.Fatal("code expired before its TTL")
	}

	// Exactly at the expiry boundary is treated as expired.
	store.now = func() time.Time { return base }
	code, err = store.Put(ctx, 7)
	if err != nil {
		t.Fatalf("Put returned error: %v", err)
	}
	store.now = func() time.Time { return base.Add(LoginCodeTTL) }
	if _, ok := store.Take(ctx, code); ok {
		t.Error("code was accepted at its exact expiry instant")
	}
}

func TestLoginCodeUnique(t *testing.T) {
	store := NewMemoryLoginCodeStore(LoginCodeTTL)
	ctx := context.Background()

	seen := make(map[string]struct{}, 100)
	for i := 0; i < 100; i++ {
		code, err := store.Put(ctx, int64(i))
		if err != nil {
			t.Fatalf("Put returned error: %v", err)
		}
		if len(code) != 43 {
			t.Fatalf("code length = %d, want 43 (32 bytes base64url)", len(code))
		}
		if _, dup := seen[code]; dup {
			t.Fatalf("Put generated a duplicate code: %q", code)
		}
		seen[code] = struct{}{}
	}
}

func TestLoginCodeSweepsExpiredEntries(t *testing.T) {
	store := NewMemoryLoginCodeStore(LoginCodeTTL)
	ctx := context.Background()

	base := time.Now()
	store.now = func() time.Time { return base }

	if _, err := store.Put(ctx, 1); err != nil {
		t.Fatalf("Put returned error: %v", err)
	}

	// A later Put sweeps the expired entry, so the map does not grow without
	// bound when nobody calls Take.
	store.now = func() time.Time { return base.Add(LoginCodeTTL + time.Second) }
	if _, err := store.Put(ctx, 2); err != nil {
		t.Fatalf("Put returned error: %v", err)
	}

	store.mu.Lock()
	size := len(store.entries)
	store.mu.Unlock()

	if size != 1 {
		t.Errorf("entries = %d, want 1 (expired entry swept)", size)
	}
}

func TestLoginCodeRejectsWhenFull(t *testing.T) {
	store := NewMemoryLoginCodeStore(LoginCodeTTL)
	ctx := context.Background()

	for i := 0; i < maxPendingLoginCodes; i++ {
		if _, err := store.Put(ctx, int64(i)); err != nil {
			t.Fatalf("Put %d returned error: %v", i, err)
		}
	}

	if _, err := store.Put(ctx, 1); err == nil {
		t.Fatal("Put accepted a code past the pending cap")
	}
}

func TestLoginCodeSweepLoopStops(t *testing.T) {
	store := NewMemoryLoginCodeStore(LoginCodeTTL)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		store.SweepLoop(ctx, time.Millisecond)
		close(done)
	}()

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("SweepLoop did not stop after its context was cancelled")
	}
}
