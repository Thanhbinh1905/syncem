package links

import (
	"sync"
	"time"
)

// Wrong passwords: five from one client, or twenty on one link from anyone,
// lock that client or link out for a minute. Failures older than a minute are
// forgotten. Password checks run at most one at a time per client and four at
// a time per link, since each one costs argon2id time and memory.
const (
	maxClientFailures = 5
	maxLinkFailures   = 20
	clientChecks      = 1
	linkChecks        = 4
	lockout           = time.Minute
	busyWait          = time.Second
)

// limit names one throttled key: at most max failures and conc checks at once.
// A right password clears all of a key's failures when clear is set, else only
// the one it was counted as.
type limit struct {
	key       string
	max, conc int
	clear     bool
}

type failures struct {
	n    int
	last time.Time
}

type throttle struct {
	mu     sync.Mutex
	now    func() time.Time
	fails  map[string]failures
	until  map[string]time.Time
	busy   map[string]int
	pruned time.Time
}

func newThrottle(now func() time.Time) *throttle {
	return &throttle{now: now, fails: map[string]failures{}, until: map[string]time.Time{}, busy: map[string]int{}}
}

// attempt counts one failure against every key before the password is checked,
// so parallel requests cannot all slip in before the first one fails. When a key
// is locked out or busy, it returns how long to wait and no done func. done
// ends the check: a right password takes the failure back.
func (t *throttle) attempt(limits ...limit) (done func(ok bool), wait time.Duration) {
	t.mu.Lock()
	defer t.mu.Unlock()
	now := t.now()
	t.prune(now)
	for _, l := range limits {
		if d := t.until[l.key].Sub(now); d > wait {
			wait = d
		}
		if t.busy[l.key] >= l.conc {
			wait = max(wait, busyWait)
		}
	}
	if wait > 0 {
		return nil, wait
	}
	locked := map[string]bool{}
	for _, l := range limits {
		f := t.fails[l.key]
		if now.Sub(f.last) >= lockout {
			f = failures{}
		}
		f.n++
		f.last = now
		t.fails[l.key] = f
		if f.n >= l.max {
			t.until[l.key] = now.Add(lockout)
			locked[l.key] = true
		}
		t.busy[l.key]++
	}
	return func(ok bool) {
		t.mu.Lock()
		defer t.mu.Unlock()
		for _, l := range limits {
			if t.busy[l.key]--; t.busy[l.key] <= 0 {
				delete(t.busy, l.key)
			}
			if !ok {
				continue
			}
			if locked[l.key] {
				delete(t.until, l.key)
			}
			if f := t.fails[l.key]; f.n > 1 && !l.clear {
				f.n--
				t.fails[l.key] = f
			} else {
				delete(t.fails, l.key)
			}
		}
	}, 0
}

func (t *throttle) prune(now time.Time) {
	if now.Sub(t.pruned) < lockout {
		return
	}
	t.pruned = now
	for k, f := range t.fails {
		if now.Sub(f.last) >= lockout {
			delete(t.fails, k)
		}
	}
	for k, u := range t.until {
		if !now.Before(u) {
			delete(t.until, k)
		}
	}
}
