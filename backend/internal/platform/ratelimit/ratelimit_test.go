package ratelimit

import (
	"testing"
	"time"
)

func TestLimiterAllowsUpToLimitThenRejects(t *testing.T) {
	l := New(3, time.Minute)

	for i := 1; i <= 3; i++ {
		if !l.Allow("a") {
			t.Fatalf("call %d rejected, want allowed", i)
		}
	}
	if l.Allow("a") {
		t.Error("fourth call allowed, want rejected")
	}
}

func TestLimiterKeysAreIndependent(t *testing.T) {
	l := New(1, time.Minute)

	if !l.Allow("a") {
		t.Fatal("first call for a rejected")
	}
	if !l.Allow("b") {
		t.Error("first call for b rejected: keys must not share a window")
	}
}

func TestLimiterWindowResets(t *testing.T) {
	l := New(1, time.Minute)
	now := time.Now()
	l.now = func() time.Time { return now }

	if !l.Allow("a") {
		t.Fatal("first call rejected")
	}
	if l.Allow("a") {
		t.Fatal("second call in the same window allowed")
	}

	now = now.Add(time.Minute)
	if !l.Allow("a") {
		t.Error("call after the window rejected, want allowed")
	}
}

func TestLimiterSweepsExpiredEntries(t *testing.T) {
	l := New(1, time.Minute)
	now := time.Now()
	l.now = func() time.Time { return now }

	l.Allow("old")
	now = now.Add(2 * time.Minute)
	l.Allow("new")

	if _, ok := l.entries["old"]; ok {
		t.Error("expired entry was not swept")
	}
}
