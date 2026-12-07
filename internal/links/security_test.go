package links

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func jarClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func TestRangeCannotBypassTheLimit(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "limit": 1})
	dl := p + "/?download"
	a := jarClient()
	if res := e.do(a, "GET", dl, nil, nil); res.status != http.StatusOK {
		t.Fatalf("first download: %d", res.status)
	}
	rng := func(c *http.Client, r string) result { return e.do(c, "GET", dl, map[string]string{"Range": r}, nil) }
	for _, r := range []string{"bytes=0-", "bytes=5-", "bytes=0-9"} {
		for range 3 {
			if res := rng(nil, r); res.status != http.StatusGone {
				t.Fatalf("%s from another browser after the limit: %d %q", r, res.status, res.body)
			}
		}
	}
	for _, r := range []string{"bytes=0-", "bytes=0-9", "bytes=1-"} {
		if res := rng(a, r); res.status != http.StatusGone {
			t.Errorf("%s by the browser that downloaded it all: %d %q", r, res.status, res.body)
		}
	}
	if l := e.store.List("")[0]; l.Used != 1 {
		t.Errorf("used = %d, want 1", l.Used)
	}
}

func TestInterruptedDownloadResumesPastTheLimit(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "limit": 1})
	dl := p + "/?download"
	a := jarClient()
	if res := e.do(a, "GET", dl, map[string]string{"Range": "bytes=0-4"}, nil); res.status != http.StatusPartialContent || res.body != "01234" {
		t.Fatalf("first part: %d %q", res.status, res.body)
	}
	if res := e.do(a, "GET", dl, map[string]string{"Range": "bytes=5-"}, nil); res.status != http.StatusPartialContent || res.body != "56789" {
		t.Fatalf("resume: %d %q", res.status, res.body)
	}
	if res := e.do(a, "GET", dl, map[string]string{"Range": "bytes=5-"}, nil); res.status != http.StatusGone {
		t.Errorf("the same part again: %d %q", res.status, res.body)
	}
	if l := e.store.List("")[0]; l.Used != 1 {
		t.Errorf("used = %d, want 1", l.Used)
	}
}

func TestUsedUpLinkStillDiesOnResume(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "limit": 1})
	dl := p + "/?download"
	a := jarClient()
	if res := e.do(a, "GET", dl, map[string]string{"Range": "bytes=0-4"}, nil); res.status != http.StatusPartialContent {
		t.Fatalf("first part: %d", res.status)
	}
	g := shareGrant
	g.Links = false
	e.src.set(g)
	if res := e.do(a, "GET", dl, map[string]string{"Range": "bytes=5-"}, nil); res.status != http.StatusGone {
		t.Errorf("resume after the option went off: %d %q", res.status, res.body)
	}
	if l := e.store.List("")[0]; l.Dead != Forbidden {
		t.Errorf("dead = %q, want %q", l.Dead, Forbidden)
	}
}

func TestPasswordRateLimitHoldsUnderConcurrency(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "password": "right"})
	var mu sync.Mutex
	checked := 0
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			req, _ := http.NewRequest("POST", e.srv.URL+p, strings.NewReader(url.Values{"password": {"nope"}}.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = io.Copy(io.Discard, res.Body)
			res.Body.Close()
			if res.StatusCode != http.StatusTooManyRequests {
				mu.Lock()
				checked++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if checked > maxClientFailures {
		t.Errorf("%d of 40 parallel wrong passwords were checked, want at most %d", checked, maxClientFailures)
	}
}

func TestRightPasswordClearsEarlierMistakes(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "password": "right"})
	form := func(pw string) io.Reader { return strings.NewReader(url.Values{"password": {pw}}.Encode()) }
	ct := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	for range 2 {
		for i := range maxClientFailures - 1 {
			if res := e.do(nil, "POST", p, ct, form("nope")); res.status != http.StatusUnauthorized {
				t.Fatalf("wrong attempt %d: %d", i+1, res.status)
			}
		}
		if res := e.do(nil, "POST", p, ct, form("right")); res.status != http.StatusSeeOther {
			t.Fatalf("right password: %d", res.status)
		}
	}
}

func TestThrottleForgetsOldFailures(t *testing.T) {
	c := &clock{time.Unix(1_700_000_000, 0)}
	th := newThrottle(c.now)
	done, _ := th.attempt(limit{"1.2.3.4", maxClientFailures, clientChecks, true})
	done(false)
	c.t = c.t.Add(lockout + time.Second)
	done, _ = th.attempt(limit{"5.6.7.8", maxClientFailures, clientChecks, true})
	done(true)
	if _, ok := th.fails["1.2.3.4"]; ok {
		t.Errorf("an old failure is still kept: %v", th.fails)
	}
}

func TestFileInsideFolderLinkDropsTrailingSlash(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share"})
	res := e.do(nil, "GET", p+"/notes.txt/", nil, nil)
	if res.status != http.StatusMovedPermanently || res.header.Get("Location") != p+"/notes.txt" {
		t.Errorf("file path with a slash: %d %q", res.status, res.header.Get("Location"))
	}
}

func TestInfoWithoutAPolicy(t *testing.T) {
	e := newEnv(t)
	_, l, err := e.store.Create(Spec{UserID: "mem", Path: "Share/notes.txt"})
	if err != nil {
		t.Fatal(err)
	}
	e.src.p.Store(nil)
	if i := e.h.info(l); i.UserName != "" || i.State == Active {
		t.Errorf("info without a policy: %+v", i)
	}
}
