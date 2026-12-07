package links

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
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

func TestVisitorsCannotForceWritesOrPileUpTokens(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt"})
	before, _ := os.ReadFile(e.store.path)
	n := maxResumes + 20
	for range n {
		if res := e.do(nil, "GET", p+"/?download", map[string]string{"Range": "bytes=0-0"}, nil); res.status != http.StatusPartialContent {
			t.Fatalf("download: %d", res.status)
		}
	}
	if after, _ := os.ReadFile(e.store.path); !bytes.Equal(before, after) {
		t.Error("each download of a link without a limit rewrote links.json")
	}
	if k := len(e.store.resumes); k > maxResumes {
		t.Errorf("%d resume tokens kept for one link, want at most %d", k, maxResumes)
	}
	if err := e.store.Flush(); err != nil {
		t.Fatal(err)
	}
	again, err := Open(e.store.path, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if l := again.List("")[0]; l.Used != int64(n) {
		t.Errorf("used after Flush = %d, want %d", l.Used, n)
	}
}

func TestIssueDropsTheOldestTokenOfALink(t *testing.T) {
	s, c, _ := open(t)
	_, l, err := s.Create(Spec{UserID: "u", Path: "Share/a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	tokens := []string{}
	for range maxResumes + 1 {
		tokens = append(tokens, s.Issue(l.ID, "v", 10, 1))
		c.t = c.t.Add(time.Second)
	}
	if s.Resume(tokens[0], l.ID, "v", 1, 1) {
		t.Error("the oldest token still resumes")
	}
	if !s.Resume(tokens[1], l.ID, "v", 1, 1) || !s.Resume(tokens[maxResumes], l.ID, "v", 1, 1) {
		t.Error("a newer token was dropped")
	}
}

func TestOnlyResponsesWithContentCount(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "limit": 1})
	dl := p + "/?download"
	later := time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)
	for _, c := range []struct {
		hdr  map[string]string
		want int
	}{
		{map[string]string{"If-Modified-Since": later}, http.StatusNotModified},
		{map[string]string{"If-Unmodified-Since": "Mon, 02 Jan 2006 15:04:05 GMT"}, http.StatusPreconditionFailed},
		{map[string]string{"Range": "bytes=10-"}, http.StatusRequestedRangeNotSatisfiable},
	} {
		if res := e.do(nil, "GET", dl, c.hdr, nil); res.status != c.want {
			t.Errorf("%v: %d, want %d", c.hdr, res.status, c.want)
		}
	}
	if l := e.store.List("")[0]; l.Used != 0 {
		t.Errorf("used = %d after responses that sent nothing", l.Used)
	}
	if res := e.do(nil, "GET", dl, nil, nil); res.status != http.StatusOK || res.body != "0123456789" {
		t.Errorf("the one download: %d %q", res.status, res.body)
	}
}

func TestRunSavesCountersOnShutdown(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt"})
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() {
		e.h.Run(ctx)
		close(stopped)
	}()
	time.Sleep(100 * time.Millisecond)
	if res := e.do(nil, "GET", p+"/?download", nil, nil); res.status != http.StatusOK {
		t.Fatalf("download: %d", res.status)
	}
	cancel()
	<-stopped
	again, err := Open(e.store.path, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if l := again.List("")[0]; l.Used != 1 {
		t.Errorf("used in links.json after shutdown = %d, want 1", l.Used)
	}
}

func TestDownloadRefusedAtTheLastMomentGetsTheGonePage(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "limit": 1})
	if res := e.do(nil, "GET", p+"/?download", nil, nil); res.status != http.StatusOK {
		t.Fatalf("the one download: %d", res.status)
	}
	page := e.do(nil, "GET", p+"/?download", nil, nil)
	if page.status != http.StatusGone {
		t.Fatalf("download after the limit: %d", page.status)
	}
	// A download that passed the state check while another used up the limit.
	rec := httptest.NewRecorder()
	r := httptest.NewRequest("GET", p+"/?download", nil)
	r.Header.Set("Accept-Language", "en")
	e.h.file(rec, r, e.store.List("")[0], "Share/notes.txt", "Share/notes.txt")
	if rec.Code != http.StatusGone || rec.Body.String() != page.body {
		t.Errorf("refused download: %d %q, want the gone page", rec.Code, rec.Body.String())
	}
	names := func(h http.Header) []string {
		out := []string{}
		for k := range h {
			if k != "Date" && k != "Content-Length" {
				out = append(out, k+": "+h.Get(k))
			}
		}
		slices.Sort(out)
		return out
	}
	if got, want := names(rec.Header()), names(page.header); !slices.Equal(got, want) {
		t.Errorf("refused download headers:\n%v\nwant the gone page's:\n%v", got, want)
	}
}
