package oauth

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	// LoginCodeTTL is how long the SPA has to exchange a one-time code. The
	// exchange happens immediately after the redirect; a minute is generous for
	// a slow page load while keeping the credential short-lived.
	LoginCodeTTL = 60 * time.Second

	// Bounds memory. Reaching this only happens during a flood of abandoned
	// logins, which the per-IP limiter also throttles.
	maxPendingLoginCodes = 10_000
)

type loginCodeEntry struct {
	userID    int64
	expiresAt time.Time
}

// MemoryLoginCodeStore is the in-memory LoginCodeStore.
//
// It stores only a user ID: tokens are minted when the code is exchanged, so a
// store entry is never itself a credential. Entries are deleted on read and
// swept on write and by SweepLoop.
//
// Single instance only: a restart or a second replica invalidates outstanding
// codes and the user simply clicks the button again.
type MemoryLoginCodeStore struct {
	mu      sync.Mutex
	entries map[string]loginCodeEntry
	ttl     time.Duration
	now     func() time.Time
}

func NewMemoryLoginCodeStore(ttl time.Duration) *MemoryLoginCodeStore {
	return &MemoryLoginCodeStore{
		entries: make(map[string]loginCodeEntry),
		ttl:     ttl,
		now:     time.Now,
	}
}

// Put stores userID under a fresh 256-bit code.
func (s *MemoryLoginCodeStore) Put(_ context.Context, userID int64) (string, error) {
	code, err := randomURLToken(32)
	if err != nil {
		return "", err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.sweepLocked(now)

	if len(s.entries) >= maxPendingLoginCodes {
		return "", errors.New("too many pending login codes")
	}

	s.entries[code] = loginCodeEntry{userID: userID, expiresAt: now.Add(s.ttl)}
	return code, nil
}

// Take consumes the code, returning the user ID exactly once. An expired entry
// is deleted and reported as a miss.
func (s *MemoryLoginCodeStore) Take(_ context.Context, code string) (int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	entry, ok := s.entries[code]
	if !ok {
		return 0, false
	}

	delete(s.entries, code)
	if !entry.expiresAt.After(s.now()) {
		return 0, false
	}

	return entry.userID, true
}

// SweepLoop removes expired entries periodically and stops when ctx is
// cancelled. It is a backstop: Put and Take already drop what they touch.
func (s *MemoryLoginCodeStore) SweepLoop(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			s.sweepLocked(s.now())
			s.mu.Unlock()
		}
	}
}

func (s *MemoryLoginCodeStore) sweepLocked(now time.Time) {
	for code, entry := range s.entries {
		if !entry.expiresAt.After(now) {
			delete(s.entries, code)
		}
	}
}
