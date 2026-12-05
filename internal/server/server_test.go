package server_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/files"
	"github.com/Thanhbinh1905/syncem/internal/server"
	"github.com/Thanhbinh1905/syncem/web"
)

func newServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	pages, err := web.NewPages()
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Now
	svc := auth.NewService("u", "pw", []byte(strings.Repeat("k", 32)), now)
	h := server.New(log, auth.NewHandler(svc, pages, log, now), files.NewHandler(files.NewService(root), pages, log, "", true), pages)
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	return ts, dir
}

func do(t *testing.T, method, u string, body io.Reader, hdr map[string]string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, u, body)
	req.SetBasicAuth("u", "pw")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func TestFileLifecycle(t *testing.T) {
	ts, dir := newServer(t)
	steps := []struct {
		method, path string
		body         string
		hdr          map[string]string
		want         int
	}{
		{"PUT", "/a/b.txt", "hi", nil, 201},
		{"PUT", "/a/b.txt", "again", map[string]string{"If-None-Match": "*"}, 409},
		{"GET", "/a/b.txt", "", nil, 200},
		{"HEAD", "/a", "", nil, 301},
		{"GET", "/a/?json", "", nil, 200},
		{"GET", "/a/?zip", "", nil, 200},
		{"MKCOL", "/c/d", "", nil, 201},
		{"MKCOL", "/c/d", "", nil, 409},
		{"MOVE", "/a/b.txt", "", map[string]string{"Destination": ts.URL + "/c/d/b.txt", "Overwrite": "F"}, 201},
		{"GET", "/a/b.txt", "", nil, 404},
		{"GET", "/c/d/b.txt", "", nil, 200},
		{"GET", "/../../etc/passwd", "", nil, 307}, // ServeMux cleans the path first
		{"GET", "/a/..%2f..%2fetc%2fpasswd", "", nil, 404},
		{"DELETE", "/", "", nil, 400},
		{"DELETE", "/c", "", nil, 204},
		{"DELETE", "/c", "", nil, 404},
		{"PATCH", "/x", "", nil, 405},
	}
	for _, s := range steps {
		res := do(t, s.method, ts.URL+s.path, strings.NewReader(s.body), s.hdr)
		if res.StatusCode != s.want {
			t.Errorf("%s %s = %d, want %d", s.method, s.path, res.StatusCode, s.want)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 { // only "a" remains
		t.Errorf("root has %d entries, want 1", len(entries))
	}
}

func TestHTMLUploadIsSandboxed(t *testing.T) {
	ts, _ := newServer(t)
	do(t, "PUT", ts.URL+"/x.html", strings.NewReader("<script>alert(1)</script>"), nil)
	res := do(t, "GET", ts.URL+"/x.html", nil, nil)
	if got := res.Header.Get("Content-Security-Policy"); got != "sandbox" {
		t.Errorf("CSP = %q, want sandbox", got)
	}
	do(t, "PUT", ts.URL+"/noext", strings.NewReader("<html><script>1</script>"), nil)
	if ct := do(t, "GET", ts.URL+"/noext", nil, nil).Header.Get("Content-Type"); ct != "application/octet-stream" {
		t.Errorf("unknown file served as %q", ct)
	}
}

func TestAuth(t *testing.T) {
	ts, _ := newServer(t)
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	// Browsers are sent to the login page; API clients get 401 without a Basic challenge.
	req, _ := http.NewRequest("GET", ts.URL+"/", nil)
	req.Header.Set("Accept", "text/html")
	res, _ := noRedirect.Do(req)
	if res.StatusCode != 303 || !strings.HasPrefix(res.Header.Get("Location"), "/login") {
		t.Errorf("browser: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res, _ = noRedirect.Get(ts.URL + "/")
	if res.StatusCode != 401 || strings.Contains(res.Header.Get("WWW-Authenticate"), "Basic") {
		t.Errorf("api: %d %q", res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}

	// Cookie login, then a forged cookie is rejected.
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, CheckRedirect: noRedirect.CheckRedirect}
	res, _ = c.PostForm(ts.URL+"/login", url.Values{"user": {"u"}, "password": {"pw"}, "remember": {"1"}, "next": {"/a/"}})
	if res.StatusCode != 303 || res.Header.Get("Location") != "/a/" {
		t.Fatalf("login: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if res, _ = c.Get(ts.URL + "/?json"); res.StatusCode != 200 {
		t.Errorf("with cookie: %d", res.StatusCode)
	}
	req, _ = http.NewRequest("GET", ts.URL+"/?json", nil)
	req.AddCookie(&http.Cookie{Name: auth.CookieName, Value: "dXw5OTk5OTk5OTk5fHI.forged"})
	if res, _ = noRedirect.Do(req); res.StatusCode != 401 {
		t.Errorf("forged cookie: %d", res.StatusCode)
	}

	// An open redirect through next is refused.
	res, _ = c.PostForm(ts.URL+"/login", url.Values{"user": {"u"}, "password": {"pw"}, "next": {"//evil.example"}})
	if res.Header.Get("Location") != "/" {
		t.Errorf("next not sanitized: %s", res.Header.Get("Location"))
	}

	// Five wrong passwords lock the client out.
	for range 5 {
		if res, err := noRedirect.PostForm(ts.URL+"/login", url.Values{"user": {"u"}, "password": {"no"}}); err == nil {
			res.Body.Close()
		}
	}
	res, _ = noRedirect.PostForm(ts.URL+"/login", url.Values{"user": {"u"}, "password": {"pw"}})
	if res.StatusCode != 429 {
		t.Errorf("after 5 failures: %d, want 429", res.StatusCode)
	}
}

func TestPasswordChangeSignsEveryoneOut(t *testing.T) {
	secret := []byte(strings.Repeat("k", 32))
	pages, err := web.NewPages()
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	build := func(password string) *httptest.Server {
		root, err := os.OpenRoot(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { root.Close() })
		svc := auth.NewService("u", password, secret, time.Now)
		ts := httptest.NewServer(server.New(log, auth.NewHandler(svc, pages, log, time.Now), files.NewHandler(files.NewService(root), pages, log, "", true), pages))
		t.Cleanup(ts.Close)
		return ts
	}

	before := build("old-password")
	req, _ := http.NewRequest("POST", before.URL+"/api/token", nil)
	req.SetBasicAuth("u", "old-password")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 200 {
		t.Fatalf("token: %v %v", err, res.StatusCode)
	}
	var body struct{ Token string }
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	check := func(ts *httptest.Server) int {
		req, _ := http.NewRequest("GET", ts.URL+"/?json", nil)
		req.Header.Set("Authorization", "Bearer "+body.Token)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if got := check(build("old-password")); got != 200 {
		t.Errorf("same password after restart: %d, want 200", got)
	}
	if got := check(build("new-password")); got != 401 {
		t.Errorf("token issued before the password change: %d, want 401", got)
	}
}
