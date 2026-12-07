package links

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/files"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/theme"
	"github.com/Thanhbinh1905/syncem/themes"
	"github.com/Thanhbinh1905/syncem/web"
)

type source struct{ p atomic.Pointer[policy.Policy] }

func (s *source) Policy() *policy.Policy { return s.p.Load() }
func (s *source) NodeID() string         { return "n0de7x" }

func (s *source) set(grants ...policy.Grant) {
	s.p.Store((&policy.Policy{Version: time.Now().UnixNano(), Users: []policy.User{
		{ID: "admin", Name: "boss", Role: policy.RoleAdmin},
		{ID: "mem", Name: "friendly", Role: policy.RoleMember},
		{ID: "other", Name: "other", Role: policy.RoleMember},
	}, Grants: grants}).Index())
}

type env struct {
	t     *testing.T
	srv   *httptest.Server
	h     *Handler
	store *Store
	src   *source
	root  string
	clock *clock
	addrs []policy.Addr
}

var shareGrant = policy.Grant{UserID: "mem", NodeID: "n0de7x", Path: "Share", Access: policy.Read, Links: true}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, root: t.TempDir(), src: &source{}, clock: &clock{time.Now()}}
	e.addrs = []policy.Addr{{URL: "http://100.64.0.1:7460", Kind: "tailscale"}, {URL: "https://files.example.com", Kind: "domain"}}
	e.src.set(shareGrant)
	for name, body := range map[string]string{
		"Share/report.pdf": "pdf bytes", "Share/sub/deep.txt": "deep", "Share/notes.txt": "0123456789",
		"Secret/key.txt": "top secret", "Share2/x.txt": "x",
	} {
		write(t, filepath.Join(e.root, name), body)
	}
	_ = os.Symlink("../Secret", filepath.Join(e.root, "Share", "escape"))
	_ = os.Symlink("../Secret/key.txt", filepath.Join(e.root, "Share", "key.txt"))
	_ = os.Symlink("sub", filepath.Join(e.root, "Share", "alias"))
	root, err := os.OpenRoot(e.root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	builtins, err := themes.Builtins()
	if err != nil {
		t.Fatal(err)
	}
	reg, err := theme.NewRegistry(t.TempDir(), builtins)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := web.NewPages(reg)
	if err != nil {
		t.Fatal(err)
	}
	if e.store, err = Open(filepath.Join(t.TempDir(), "links.json"), e.clock.now); err != nil {
		t.Fatal(err)
	}
	svc := files.NewService(root)
	e.h = NewHandler(e.store, svc, pages, e.src, func() []policy.Addr { return e.addrs }, slog.New(slog.NewTextHandler(io.Discard, nil)), e.clock.now)
	mux := http.NewServeMux()
	mux.Handle(web.AssetsPrefix, pages.Assets())
	// The test guard signs in whoever X-User names.
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			pol := e.src.Policy()
			u, ok := pol.User(r.Header.Get("X-User"))
			if !ok {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			p := &auth.Principal{User: u, Session: policy.Session{ID: "s", UserID: u.ID}, View: pol.View(u, "n0de7x", nil)}
			next.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
		})
	}
	e.h.Register(mux, guard)
	e.srv = httptest.NewServer(mux)
	t.Cleanup(e.srv.Close)
	return e
}

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

type result struct {
	status int
	body   string
	header http.Header
}

func (e *env) do(c *http.Client, method, u string, hdr map[string]string, body io.Reader) result {
	e.t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+u, body)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("Accept-Language", "en")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	if c == nil {
		c = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return result{res.StatusCode, string(b), res.Header}
}

// create makes a link through the API as user and returns its path on this server.
func (e *env) create(user string, body map[string]any) (string, result) {
	e.t.Helper()
	b, _ := json.Marshal(body)
	res := e.do(nil, "POST", "/api/links", map[string]string{"X-User": user}, bytes.NewReader(b))
	if res.status != http.StatusOK {
		return "", res
	}
	var v struct{ URL string }
	if err := json.Unmarshal([]byte(res.body), &v); err != nil {
		e.t.Fatal(err)
	}
	u, err := url.Parse(v.URL)
	if err != nil {
		e.t.Fatal(err)
	}
	return u.Path, res
}

func (e *env) mustCreate(user string, body map[string]any) string {
	e.t.Helper()
	p, res := e.create(user, body)
	if p == "" {
		e.t.Fatalf("create %v: %d %s", body, res.status, res.body)
	}
	return p
}

const goneText = "Link no longer available"

func TestCreateNeedsTheLinkOption(t *testing.T) {
	e := newEnv(t)
	if _, res := e.create("other", map[string]any{"path": "/Share/notes.txt"}); res.status != http.StatusNotFound {
		t.Errorf("user without a grant: %d", res.status)
	}
	e.src.set(shareGrant, policy.Grant{UserID: "other", NodeID: "n0de7x", Path: "Share", Access: policy.Write})
	if _, res := e.create("other", map[string]any{"path": "/Share/notes.txt"}); res.status != http.StatusForbidden {
		t.Errorf("write grant without the link option: %d %s", res.status, res.body)
	}
	if _, res := e.create("mem", map[string]any{"path": "/Secret/key.txt"}); res.status != http.StatusNotFound {
		t.Errorf("outside the grant: %d", res.status)
	}
	if _, res := e.create("mem", map[string]any{"path": "/Share/key.txt"}); res.status == http.StatusOK {
		t.Errorf("symlink leading out of the grant: %d", res.status)
	}
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt"})
	if !strings.HasPrefix(p, Prefix) || len(strings.TrimPrefix(p, Prefix)) < 22 {
		t.Errorf("link path %q", p)
	}
	e.mustCreate("admin", map[string]any{"path": "/Secret"})
}

func TestCreateUsesAPublicAddress(t *testing.T) {
	e := newEnv(t)
	b, _ := json.Marshal(map[string]any{"path": "Share/notes.txt"})
	res := e.do(nil, "POST", "/api/links", map[string]string{"X-User": "mem"}, bytes.NewReader(b))
	var v struct {
		URL  string
		URLs []struct{ Kind, URL string }
	}
	_ = json.Unmarshal([]byte(res.body), &v)
	if !strings.HasPrefix(v.URL, "https://files.example.com/__syncem/s/") || len(v.URLs) != 1 {
		t.Errorf("created %s", res.body)
	}
	e.addrs = []policy.Addr{{URL: "http://100.64.0.1:7460", Kind: "tailscale"}, {URL: "http://127.0.0.1:7460", Kind: "extra"}}
	_, res = e.create("mem", map[string]any{"path": "Share/notes.txt"})
	if res.status != http.StatusConflict || !strings.Contains(res.body, `"code":"no_public_address"`) {
		t.Errorf("without a public address: %d %s", res.status, res.body)
	}
	if n := len(e.store.List("")); n != 1 {
		t.Errorf("%d links stored, want 1", n)
	}
}

func TestFileLinkPage(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "limit": 3})
	res := e.do(nil, "GET", p, nil, nil)
	if res.status != 200 || !strings.Contains(res.body, "notes.txt") || !strings.Contains(res.body, "10 B") || !strings.Contains(res.body, "3 downloads left") {
		t.Fatalf("file page: %d %s", res.status, res.body)
	}
	for k, want := range map[string]string{"Referrer-Policy": "no-referrer", "X-Robots-Tag": "noindex, nofollow", "Content-Security-Policy": web.PageCSP} {
		if got := res.header.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
	for _, leak := range []string{"friendly", "Share/", "n0de7x", "boss"} {
		if strings.Contains(res.body, leak) {
			t.Errorf("public page shows %q", leak)
		}
	}
	dl := e.do(nil, "GET", p+"/?download", nil, nil)
	if dl.status != 200 || dl.body != "0123456789" || !strings.HasPrefix(dl.header.Get("Content-Disposition"), "attachment") {
		t.Fatalf("download: %d %q %v", dl.status, dl.body, dl.header)
	}
	if dl.header.Get("Referrer-Policy") != "no-referrer" || dl.header.Get("Content-Security-Policy") != "sandbox" {
		t.Errorf("download headers %v", dl.header)
	}
	if res := e.do(nil, "GET", p+"/other.txt", nil, nil); res.status != http.StatusGone {
		t.Errorf("path below a file link: %d", res.status)
	}
}

func TestFolderLinkStaysInside(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share"})
	res := e.do(nil, "GET", p, nil, nil)
	if res.status != 200 {
		t.Fatalf("folder page: %d %s", res.status, res.body)
	}
	for _, want := range []string{"report.pdf", "notes.txt", "sub", "alias", "Download all (.zip)"} {
		if !strings.Contains(res.body, want) {
			t.Errorf("listing lacks %q", want)
		}
	}
	for _, hidden := range []string{"escape", "key.txt"} {
		if strings.Contains(res.body, hidden) {
			t.Errorf("listing shows %q, a symlink out of the folder", hidden)
		}
	}
	if res := e.do(nil, "GET", p+"/sub/", nil, nil); res.status != 200 || !strings.Contains(res.body, "deep.txt") {
		t.Errorf("subfolder: %d", res.status)
	}
	if res := e.do(nil, "GET", p+"/alias/deep.txt", nil, nil); res.status != 200 || res.body != "deep" {
		t.Errorf("symlink inside the folder: %d %q", res.status, res.body)
	}
	for _, bad := range []string{
		"/escape/key.txt", "/key.txt", "/escape/", "/%2e%2e/Secret/key.txt", "/..%2fSecret%2fkey.txt",
		"/sub/..%2f..%2fSecret/key.txt", "/%2e%2e%2f%2e%2e%2fShare2/x.txt",
	} {
		res := e.do(nil, "GET", p+bad, nil, nil)
		if strings.Contains(res.body, "top secret") || res.body == "x" || res.status == 200 && !strings.Contains(res.body, "report.pdf") {
			t.Errorf("%s reached outside the folder: %d %q", bad, res.status, res.body)
		}
	}
}

func TestDownloadsCountOnceAndRangeResumes(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share", "limit": 2})
	a := jarClient()
	if res := e.do(a, "GET", p+"/notes.txt", map[string]string{"Range": "bytes=0-4"}, nil); res.status != http.StatusPartialContent {
		t.Fatalf("first part: %d", res.status)
	}
	if res := e.do(a, "GET", p+"/notes.txt", map[string]string{"Range": "bytes=5-7"}, nil); res.status != http.StatusPartialContent || res.body != "567" {
		t.Fatalf("resume: %d %q", res.status, res.body)
	}
	if res := e.do(nil, "HEAD", p+"/notes.txt", nil, nil); res.status != 200 {
		t.Errorf("HEAD: %d", res.status)
	}
	if l := e.store.List("")[0]; l.Used != 1 {
		t.Fatalf("used = %d after a download, resumes and HEAD; want 1", l.Used)
	}
	res := e.do(nil, "GET", p+"/?zip", nil, nil)
	zr, err := zip.NewReader(bytes.NewReader([]byte(res.body)), int64(len(res.body)))
	if res.status != 200 || err != nil {
		t.Fatalf("zip: %d %v", res.status, err)
	}
	for _, f := range zr.File {
		if strings.Contains(f.Name, "key.txt") || strings.Contains(f.Name, "escape") {
			t.Errorf("zip holds %s, a symlink out of the folder", f.Name)
		}
	}
	if l := e.store.List("")[0]; l.Used != 2 {
		t.Fatalf("used = %d after the zip, want 2", l.Used)
	}
	// The limit is reached: nothing new is served, but the counted download may resume.
	for _, u := range []string{p, p + "/report.pdf", p + "/?zip", p + "/sub/"} {
		if res := e.do(nil, "GET", u, nil, nil); res.status != http.StatusGone || !strings.Contains(res.body, goneText) {
			t.Errorf("%s after the limit: %d", u, res.status)
		}
	}
	if res := e.do(a, "GET", p+"/notes.txt", map[string]string{"Range": "bytes=8-"}, nil); res.status != http.StatusPartialContent || res.body != "89" {
		t.Errorf("resume after the limit: %d %q", res.status, res.body)
	}
	if res := e.do(a, "GET", p+"/report.pdf", map[string]string{"Range": "bytes=1-"}, nil); res.status != http.StatusGone {
		t.Errorf("Range on a file never downloaded, after the limit: %d", res.status)
	}
}

func TestExpiredLinkIsGone(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "expires": "1h"})
	if res := e.do(nil, "GET", p, nil, nil); res.status != 200 || !strings.Contains(res.body, "Expires in 60 min") {
		t.Fatalf("fresh link: %d", res.status)
	}
	e.clock.t = e.clock.t.Add(time.Hour)
	for _, u := range []string{p, p + "/?download"} {
		if res := e.do(nil, "GET", u, nil, nil); res.status != http.StatusGone || !strings.Contains(res.body, goneText) || strings.Contains(res.body, "0123456789") {
			t.Errorf("%s after expiry: %d", u, res.status)
		}
	}
}

func TestRevokedLinkIsGone(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt"})
	id := e.store.List("")[0].ID
	if res := e.do(nil, "DELETE", "/api/links/"+id, map[string]string{"X-User": "other"}, nil); res.status != http.StatusNotFound {
		t.Errorf("another member revoked it: %d", res.status)
	}
	if res := e.do(nil, "DELETE", "/api/links/"+id, map[string]string{"X-User": "mem"}, nil); res.status != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", res.status, res.body)
	}
	if res := e.do(nil, "GET", p+"/?download", nil, nil); res.status != http.StatusGone {
		t.Errorf("revoked link: %d", res.status)
	}
	e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt"})
	id = e.store.List("")[0].ID
	if res := e.do(nil, "DELETE", "/api/links/"+id, map[string]string{"X-User": "admin"}, nil); res.status != http.StatusNoContent {
		t.Errorf("admin revoke: %d", res.status)
	}
}

func TestLinkDiesWithItsPermission(t *testing.T) {
	cases := map[string]func(e *env){
		"option off":    func(e *env) { g := shareGrant; g.Links = false; e.src.set(g) },
		"grant removed": func(e *env) { e.src.set() },
		"user locked": func(e *env) {
			pol := *e.src.Policy()
			pol.Users = append([]policy.User(nil), pol.Users...)
			pol.Users[1].Locked = true
			pol.Version++
			e.src.p.Store(pol.Index())
		},
		"item deleted": func(e *env) { os.Remove(filepath.Join(e.root, "Share", "notes.txt")) },
		"item moved": func(e *env) {
			if err := os.Rename(filepath.Join(e.root, "Share", "notes.txt"), filepath.Join(e.root, "Share", "moved.txt")); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, lose := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt"})
			lose(e)
			if res := e.do(nil, "GET", p+"/?download", nil, nil); res.status != http.StatusGone || strings.Contains(res.body, "0123456789") {
				t.Fatalf("after losing it: %d %q", res.status, res.body)
			}
			// Giving it back does not bring the link back.
			e.src.set(shareGrant)
			write(t, filepath.Join(e.root, "Share", "notes.txt"), "0123456789")
			if res := e.do(nil, "GET", p, nil, nil); res.status != http.StatusGone {
				t.Errorf("after giving it back: %d", res.status)
			}
		})
	}
}

func TestPasswordProtectedLink(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share", "password": "open sesame"})
	other := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "password": "open sesame"})
	for _, u := range []string{p, p + "/notes.txt", p + "/?zip", p + "/sub/"} {
		res := e.do(nil, "GET", u, nil, nil)
		if res.status != http.StatusUnauthorized || !strings.Contains(res.body, `name="password"`) || strings.Contains(res.body, "report.pdf") || strings.Contains(res.body, "0123456789") {
			t.Errorf("%s without the password: %d", u, res.status)
		}
	}
	form := func(pw string) io.Reader { return strings.NewReader(url.Values{"password": {pw}}.Encode()) }
	ct := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	if res := e.do(nil, "POST", p, ct, form("wrong")); res.status != http.StatusUnauthorized || !strings.Contains(res.body, "Wrong password") {
		t.Errorf("wrong password: %d", res.status)
	}
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	res := e.do(c, "POST", p, ct, form("open sesame"))
	if res.status != 200 || !strings.Contains(res.body, "report.pdf") {
		t.Fatalf("right password: %d %s", res.status, res.body)
	}
	u, _ := url.Parse(e.srv.URL + p)
	cookies := jar.Cookies(u)
	if len(cookies) != 1 || strings.Contains(cookies[0].Value, "open sesame") {
		t.Fatalf("cookies %v", cookies)
	}
	if res := e.do(c, "GET", p+"/notes.txt", nil, nil); res.body != "0123456789" {
		t.Errorf("download with the cookie: %d", res.status)
	}
	if res := e.do(c, "GET", other, nil, nil); res.status != http.StatusUnauthorized {
		t.Errorf("the cookie of one link opened another: %d", res.status)
	}
	// The cookie is scoped to the link's path.
	hdr := map[string]string{"Cookie": passCookie + "=" + cookies[0].Value}
	if res := e.do(nil, "GET", other, hdr, nil); res.status != http.StatusUnauthorized {
		t.Errorf("forged cookie on another link: %d", res.status)
	}
	e.clock.t = e.clock.t.Add(PassTTL)
	if res := e.do(c, "GET", p, nil, nil); res.status != http.StatusUnauthorized {
		t.Errorf("after the cookie expired: %d", res.status)
	}
}

func TestPasswordRateLimit(t *testing.T) {
	e := newEnv(t)
	p := e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "password": "right"})
	form := func(pw string) io.Reader { return strings.NewReader(url.Values{"password": {pw}}.Encode()) }
	ct := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	for i := range maxClientFailures {
		if res := e.do(nil, "POST", p, ct, form("nope")); res.status != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i+1, res.status)
		}
	}
	res := e.do(nil, "POST", p, ct, form("right"))
	if res.status != http.StatusTooManyRequests || res.header.Get("Retry-After") == "" {
		t.Fatalf("right password while locked out: %d", res.status)
	}
	e.clock.t = e.clock.t.Add(lockout)
	if res := e.do(nil, "POST", p, ct, form("right")); res.status != http.StatusSeeOther {
		t.Errorf("after the lockout: %d", res.status)
	}
}

func TestListOwnLinksAndAdminSeesAll(t *testing.T) {
	e := newEnv(t)
	e.mustCreate("mem", map[string]any{"path": "/Share/notes.txt", "limit": 5, "password": "x"})
	e.mustCreate("admin", map[string]any{"path": "/Secret"})
	list := func(user, q string) []Info {
		res := e.do(nil, "GET", "/api/links"+q, map[string]string{"X-User": user}, nil)
		var v struct{ Links []Info }
		if err := json.Unmarshal([]byte(res.body), &v); err != nil {
			t.Fatal(res.body)
		}
		return v.Links
	}
	mine := list("mem", "?all")
	if len(mine) != 1 || mine[0].Path != "Share/notes.txt" || mine[0].Limit != 5 || !mine[0].Password || mine[0].State != Active || mine[0].UserName != "friendly" {
		t.Errorf("member's links %+v", mine)
	}
	if all := list("admin", "?all"); len(all) != 2 {
		t.Errorf("admin sees %d links, want 2", len(all))
	}
	if own := list("admin", ""); len(own) != 1 {
		t.Errorf("admin's own links: %d", len(own))
	}
	if strings.Contains(e.do(nil, "GET", "/api/links", map[string]string{"X-User": "mem"}, nil).body, "hash") {
		t.Error("the list shows the secret's hash")
	}
}
