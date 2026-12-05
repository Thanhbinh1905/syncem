package auth

import (
	"sync"
	"time"
)

const (
	maxFailures = 5
	lockout     = time.Minute
)

// throttle locks a client IP out for a minute after five failed logins.
type throttle struct {
	mu    sync.Mutex
	now   func() time.Time
	fails map[string]int
	until map[string]time.Time
}

func newThrottle(now func() time.Time) *throttle {
	return &throttle{now: now, fails: map[string]int{}, until: map[string]time.Time{}}
}

func (t *throttle) blocked(ip string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	if d := t.until[ip].Sub(t.now()); d > 0 {
		return d
	}
	delete(t.until, ip)
	return 0
}

func (t *throttle) fail(ip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fails[ip]++
	if t.fails[ip] >= maxFailures {
		t.until[ip] = t.now().Add(lockout)
		delete(t.fails, ip)
	}
}

func (t *throttle) reset(ip string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.fails, ip)
	delete(t.until, ip)
}
