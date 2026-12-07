package oauth

import (
	"sync"
	"time"
)

// limiterWindow is the fixed window each client is allowed perLimit requests in.
const limiterWindow = time.Minute

type limiterEntry struct {
	count   int
	resetAt time.Time
}

// rateLimiter is a per-client fixed-window limiter for the three OAuth
// endpoints. It is intentionally small and in-process: one instance is enough to
// blunt a scripted flood, and a shared store is not worth the dependency until
// the API runs more than one replica.
type rateLimiter struct {
	mu        sync.Mutex
	entries   map[string]limiterEntry
	limit     int
	window    time.Duration
	now       func() time.Time
	lastSweep time.Time
}

func newRateLimiter(limit int) *rateLimiter {
	return &rateLimiter{
		entries: make(map[string]limiterEntry),
		limit:   limit,
		window:  limiterWindow,
		now:     time.Now,
	}
}

// allow records a request for key and reports whether it is within the limit.
func (l *rateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweepLocked(now)

	entry, ok := l.entries[key]
	if !ok || !now.Before(entry.resetAt) {
		l.entries[key] = limiterEntry{count: 1, resetAt: now.Add(l.window)}
		return true
	}

	entry.count++
	l.entries[key] = entry
	return entry.count <= l.limit
}

// sweepLocked drops expired windows at most once per window, so a flood of
// distinct keys cannot pin the map forever.
func (l *rateLimiter) sweepLocked(now time.Time) {
	if now.Before(l.lastSweep.Add(l.window)) {
		return
	}
	l.lastSweep = now
	for key, entry := range l.entries {
		if !now.Before(entry.resetAt) {
			delete(l.entries, key)
		}
	}
}
