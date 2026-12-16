// Package ratelimit is the one fixed-window, in-memory limiter used by every
// module (public booking form, guest QR writes, staff login). It is enough for
// the single-instance deployment; swap for a shared store if the API scales out.
package ratelimit

import (
	"sync"
	"time"
)

// maxKeys bounds memory: expired windows are swept once this many keys exist.
const maxKeys = 10_000

type window struct {
	start time.Time
	n     int
}

// Limiter allows at most limit hits per key in each window.
type Limiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	Now    func() time.Time // injectable for tests
	hits   map[string]*window
}

func New(limit int, per time.Duration) *Limiter {
	return &Limiter{limit: limit, window: per, Now: time.Now, hits: map[string]*window{}}
}

// Allow records a hit for key and reports whether it is within the limit.
func (l *Limiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.current(key, true)
	if w.n >= l.limit {
		return false
	}
	w.n++
	return true
}

// Blocked reports whether key has used up its window, without recording a hit.
// Pair it with Allow to count only failures (e.g. wrong PINs).
func (l *Limiter) Blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	w := l.current(key, false)
	return w != nil && w.n >= l.limit
}

// Reset forgets key (e.g. after a successful login).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

// current returns key's live window, starting a new one when create is set.
// Caller holds l.mu.
func (l *Limiter) current(key string, create bool) *window {
	now := l.Now()
	if len(l.hits) >= maxKeys {
		for k, w := range l.hits {
			if now.Sub(w.start) >= l.window {
				delete(l.hits, k)
			}
		}
	}
	w := l.hits[key]
	if w != nil && now.Sub(w.start) < l.window {
		return w
	}
	if !create {
		delete(l.hits, key)
		return nil
	}
	w = &window{start: now}
	l.hits[key] = w
	return w
}
