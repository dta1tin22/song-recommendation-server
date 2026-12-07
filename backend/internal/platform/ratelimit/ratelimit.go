// Package ratelimit is a small in-process, fixed-window limiter keyed by an
// arbitrary string (a client address, an email, ...). It is a leaf package.
//
// One instance is enough to blunt a scripted flood. State lives in memory, so the
// limit is per process: a shared store becomes worth its dependency only once the
// API runs more than one replica.
package ratelimit

import (
	"sync"
	"time"
)

type entry struct {
	count   int
	resetAt time.Time
}

// Limiter allows at most limit calls per key in each window.
type Limiter struct {
	mu        sync.Mutex
	entries   map[string]entry
	limit     int
	window    time.Duration
	now       func() time.Time
	lastSweep time.Time
}

// New returns a Limiter that allows limit calls per key every window.
func New(limit int, window time.Duration) *Limiter {
	return &Limiter{
		entries: make(map[string]entry),
		limit:   limit,
		window:  window,
		now:     time.Now,
	}
}

// Allow records a call for key and reports whether it is within the limit. A
// rejected call still counts, so hammering a key does not shorten its window.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.sweepLocked(now)

	e, ok := l.entries[key]
	if !ok || !now.Before(e.resetAt) {
		l.entries[key] = entry{count: 1, resetAt: now.Add(l.window)}
		return true
	}

	e.count++
	l.entries[key] = e
	return e.count <= l.limit
}

// sweepLocked drops expired windows at most once per window, so a flood of
// distinct keys cannot pin the map forever.
func (l *Limiter) sweepLocked(now time.Time) {
	if now.Before(l.lastSweep.Add(l.window)) {
		return
	}
	l.lastSweep = now
	for key, e := range l.entries {
		if !now.Before(e.resetAt) {
			delete(l.entries, key)
		}
	}
}
