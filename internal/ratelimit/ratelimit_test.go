package ratelimit

import (
	"testing"
	"time"
)

func TestAllowWindow(t *testing.T) {
	now := time.Unix(0, 0)
	l := New(2, time.Minute)
	l.Now = func() time.Time { return now }
	if !l.Allow("a") || !l.Allow("a") || l.Allow("a") {
		t.Fatal("want 2 allowed then blocked")
	}
	if !l.Allow("b") {
		t.Fatal("keys must be independent")
	}
	now = now.Add(time.Minute)
	if !l.Allow("a") {
		t.Fatal("new window must allow again")
	}
}

func TestBlockedAndReset(t *testing.T) {
	l := New(2, time.Minute)
	if l.Blocked("k") {
		t.Fatal("unknown key is not blocked")
	}
	l.Allow("k")
	l.Allow("k")
	if !l.Blocked("k") {
		t.Fatal("want blocked after limit")
	}
	l.Reset("k")
	if l.Blocked("k") {
		t.Fatal("reset must unblock")
	}
}
