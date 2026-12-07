package links

import (
	"sync"
	"time"
)

// Wrong passwords: five in a row from one client, or twenty on one link from
// anyone, lock that client or link out for a minute.
const (
	maxClientFailures = 5
	maxLinkFailures   = 20
	lockout           = time.Minute
)

type throttle struct {
	mu    sync.Mutex
	now   func() time.Time
	fails map[string]int
	until map[string]time.Time
}

func newThrottle(now func() time.Time) *throttle {
	return &throttle{now: now, fails: map[string]int{}, until: map[string]time.Time{}}
}

// blocked returns how long the longest lockout among keys still lasts.
func (t *throttle) blocked(keys ...string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	var wait time.Duration
	for _, k := range keys {
		if d := t.until[k].Sub(t.now()); d > wait {
			wait = d
		} else if d <= 0 {
			delete(t.until, k)
		}
	}
	return wait
}

func (t *throttle) fail(key string, max int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.fails[key]++
	if t.fails[key] >= max {
		t.until[key] = t.now().Add(lockout)
		delete(t.fails, key)
	}
}

func (t *throttle) reset(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.fails, key)
}
