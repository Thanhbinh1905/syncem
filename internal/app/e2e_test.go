package app_test

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/app"
	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/client"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/relay"
)

type req struct {
	method, url string
	body        string
	hdr         map[string]string
	basic       [2]string
	bearer      string
}

func send(t *testing.T, c *http.Client, r req) (*http.Response, string) {
	t.Helper()
	hr, err := http.NewRequest(r.method, r.url, strings.NewReader(r.body))
	if err != nil {
		t.Fatal(err)
	}
	lang := os.Getenv("SYNCEM_E2E_LANGUAGE")
	if lang == "" {
		lang = "vi"
	}
	hr.Header.Set("Accept-Language", lang)
	for k, v := range r.hdr {
		hr.Header.Set(k, v)
	}
	if r.basic[0] != "" {
		hr.SetBasicAuth(r.basic[0], r.basic[1])
	}
	if r.bearer != "" {
		hr.Header.Set("Authorization", "Bearer "+r.bearer)
	}
	if c == nil {
		c = apptest.NoRedirect
	}
	res, err := c.Do(hr)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	return res, string(b)
}

var admin = [2]string{apptest.Admin, apptest.Password}

var api = map[string]string{"X-Syncem": "1", "Content-Type": "application/json"}

func token(t *testing.T, base, user, pass string) string {
	t.Helper()
	res, body := send(t, nil, req{method: "POST", url: base + "/api/token", basic: [2]string{user, pass}})
	if res.StatusCode != 200 {
		t.Fatalf("token: %d %s", res.StatusCode, body)
	}
	var v struct{ Token string }
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatal(err)
	}
	return v.Token
}

func browser(t *testing.T) *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: apptest.NoRedirect.CheckRedirect}
}

func TestFileLifecycle(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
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
		{"MOVE", "/a/b.txt", "", map[string]string{"Destination": n.URL + "/c/d/b.txt", "Overwrite": "F"}, 201},
		{"GET", "/a/b.txt", "", nil, 404},
		{"GET", "/c/d/b.txt", "", nil, 200},
		{"GET", "/../../etc/passwd", "", nil, 307}, // ServeMux cleans the path first
		{"GET", "/a/..%2f..%2fetc%2fpasswd", "", nil, 404},
		{"DELETE", "/", "", nil, 403},
		{"DELETE", "/c", "", nil, 204},
		{"DELETE", "/c", "", nil, 404},
		{"PATCH", "/x", "", nil, 405},
	}
	for _, s := range steps {
		res, _ := send(t, nil, req{method: s.method, url: n.URL + s.path, body: s.body, hdr: s.hdr, basic: admin})
		if res.StatusCode != s.want {
			t.Errorf("%s %s = %d, want %d", s.method, s.path, res.StatusCode, s.want)
		}
	}
	if entries, _ := os.ReadDir(n.Root); len(entries) != 1 {
		t.Errorf("root has %d entries, want 1", len(entries))
	}
}

func TestHTMLUploadIsSandboxed(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	send(t, nil, req{method: "PUT", url: n.URL + "/x.html", body: "<script>alert(1)</script>", basic: admin})
	res, _ := send(t, nil, req{method: "GET", url: n.URL + "/x.html", basic: admin})
	if got := res.Header.Get("Content-Security-Policy"); got != "sandbox" {
		t.Errorf("CSP = %q, want sandbox", got)
	}
	send(t, nil, req{method: "PUT", url: n.URL + "/noext", body: "<html><script>1</script>", basic: admin})
	if res, _ := send(t, nil, req{method: "GET", url: n.URL + "/noext", basic: admin}); res.Header.Get("Content-Type") != "application/octet-stream" {
		t.Errorf("unknown file served as %q", res.Header.Get("Content-Type"))
	}
}

func TestBrowserLogin(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})

	// Browsers are sent to the login page; API clients get 401 without a Basic challenge.
	res, _ := send(t, nil, req{method: "GET", url: n.URL + "/", hdr: map[string]string{"Accept": "text/html"}})
	if res.StatusCode != 303 || !strings.HasPrefix(res.Header.Get("Location"), "/login") {
		t.Errorf("browser: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	res, _ = send(t, nil, req{method: "GET", url: n.URL + "/"})
	if res.StatusCode != 401 || strings.Contains(res.Header.Get("WWW-Authenticate"), "Basic") {
		t.Errorf("api: %d %q", res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}

	c := browser(t)
	res, err := c.PostForm(n.URL+"/login", url.Values{"user": {"U"}, "password": {apptest.Password}, "remember": {"1"}, "next": {"/a/"}})
	if err != nil || res.StatusCode != 303 || res.Header.Get("Location") != "/a/" {
		t.Fatalf("login: %v %d %s", err, res.StatusCode, res.Header.Get("Location"))
	}
	if res, _ := send(t, c, req{method: "GET", url: n.URL + "/?json"}); res.StatusCode != 200 {
		t.Errorf("with cookie: %d", res.StatusCode)
	}
	hr, _ := http.NewRequest("GET", n.URL+"/?json", nil)
	hr.AddCookie(&http.Cookie{Name: auth.CookieName, Value: "v2.e30.forged"})
	if res, _ := apptest.NoRedirect.Do(hr); res.StatusCode != 401 {
		t.Errorf("forged cookie: %d", res.StatusCode)
	}

	// An open redirect through next or to is refused.
	res, _ = c.PostForm(n.URL+"/login", url.Values{"user": {"u"}, "password": {apptest.Password}, "next": {"//evil.example"}, "to": {"https://evil.example"}})
	if res.Header.Get("Location") != "/" {
		t.Errorf("redirect not sanitized: %s", res.Header.Get("Location"))
	}

	// Logging out ends the session on the server, not just in the browser.
	var sessions struct{ Sessions []control.SessionInfo }
	_, body := send(t, c, req{method: "GET", url: n.URL + "/api/me/sessions"})
	_ = json.Unmarshal([]byte(body), &sessions)
	before := len(sessions.Sessions)
	send(t, c, req{method: "DELETE", url: n.URL + "/api/session", hdr: api})
	if got := len(n.App.Control.Sessions("")); got != before-1 {
		t.Errorf("sessions after logout = %d, want %d", got, before-1)
	}

	// Five wrong passwords lock the client out.
	for range 5 {
		send(t, nil, req{method: "POST", url: n.URL + "/login", body: "user=u&password=nope", hdr: map[string]string{"Content-Type": "application/x-www-form-urlencoded"}})
	}
	res, _ = send(t, nil, req{method: "POST", url: n.URL + "/login", body: "user=u&password=" + apptest.Password, hdr: map[string]string{"Content-Type": "application/x-www-form-urlencoded"}})
	if res.StatusCode != 429 {
		t.Errorf("after 5 failures: %d, want 429", res.StatusCode)
	}
}

func TestPasswordChangeSignsEveryoneOut(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	cli := token(t, n.URL, apptest.Admin, apptest.Password)
	c := browser(t)
	if res, err := c.PostForm(n.URL+"/login", url.Values{"user": {"u"}, "password": {apptest.Password}}); err != nil {
		t.Fatal(err)
	} else {
		res.Body.Close()
	}

	res, body := send(t, c, req{method: "POST", url: n.URL + "/api/me/password", hdr: api, body: `{"old":"wrong-one","new":"password2"}`})
	if res.StatusCode != 403 || !strings.Contains(body, languageText("Mật khẩu hiện tại", "The current password is incorrect.")) {
		t.Fatalf("wrong old password: %d %s", res.StatusCode, body)
	}
	res, body = send(t, c, req{method: "POST", url: n.URL + "/api/me/password", hdr: api, body: `{"old":"password1","new":"password2"}`})
	if res.StatusCode != 204 {
		t.Fatalf("change: %d %s", res.StatusCode, body)
	}
	if res, _ := send(t, nil, req{method: "GET", url: n.URL + "/?json", bearer: cli}); res.StatusCode != 401 {
		t.Errorf("CLI token after a password change: %d, want 401", res.StatusCode)
	}
	if res, _ := send(t, c, req{method: "GET", url: n.URL + "/?json"}); res.StatusCode != 200 {
		t.Errorf("the browser that changed it stays signed in: %d", res.StatusCode)
	}
}

func TestCSRFHeader(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	tok := token(t, n.URL, apptest.Admin, apptest.Password)
	res, _ := send(t, nil, req{method: "POST", url: n.URL + "/api/me/tokens", body: `{}`, bearer: tok})
	if res.StatusCode != 403 {
		t.Errorf("without X-Syncem: %d, want 403", res.StatusCode)
	}
	res, _ = send(t, nil, req{method: "POST", url: n.URL + "/api/me/tokens", body: `{}`, bearer: tok, hdr: api})
	if res.StatusCode != 200 {
		t.Errorf("with X-Syncem: %d", res.StatusCode)
	}
}

func TestSetupInviteAndPermissions(t *testing.T) {
	n := apptest.Start(t, apptest.Options{NoAdmin: true})
	res, _ := send(t, nil, req{method: "GET", url: n.URL + "/", hdr: map[string]string{"Accept": "text/html"}})
	if res.Header.Get("Location") != "/setup" {
		t.Fatalf("first visit goes to %q", res.Header.Get("Location"))
	}
	code, err := os.ReadFile(filepath.Join(n.StateDir, "setup-code"))
	if err != nil {
		t.Fatal(err)
	}
	form := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	res, body := send(t, nil, req{method: "POST", url: n.URL + "/setup", hdr: form, body: "action=create&code=wrong&user=boss&password=password1&confirm=password1"})
	if res.StatusCode != 400 || !strings.Contains(body, languageText("Mã không đúng", "The code is incorrect or has expired.")) {
		t.Fatalf("wrong setup code: %d", res.StatusCode)
	}
	boss := browser(t)
	res, _ = send(t, boss, req{method: "POST", url: n.URL + "/setup", hdr: form, body: "action=create&code=" + strings.TrimSpace(string(code)) + "&user=boss&password=password1&confirm=password1"})
	if res.StatusCode != 303 {
		t.Fatalf("setup: %d", res.StatusCode)
	}
	for _, c := range res.Cookies() {
		u, _ := url.Parse(n.URL)
		boss.Jar.SetCookies(u, []*http.Cookie{c})
	}

	// The admin fills the drive and invites lan with write on Photos (1 KB quota) and read on Movies.
	for _, p := range []string{"/Photos/a.jpg", "/Movies/m.mp4", "/Secret/s.txt"} {
		send(t, boss, req{method: "PUT", url: n.URL + p, body: "12345"})
	}
	// Links the drive's owner made inside a shared folder do not open the folders they lead to.
	if err := os.Symlink("../Secret", filepath.Join(n.Root, "Photos", "secret-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../Secret/s.txt", filepath.Join(n.Root, "Movies", "s-link.txt")); err != nil {
		t.Fatal(err)
	}
	spec := control.InviteSpec{Name: "lan", Grants: []policy.Grant{
		{NodeID: n.App.NodeID, Path: "Photos", Access: policy.Write, Quota: 1024},
		{NodeID: n.App.NodeID, Path: "Movies", Access: policy.Read},
	}}
	b, _ := json.Marshal(spec)
	res, body = send(t, boss, req{method: "POST", url: n.URL + "/api/admin/invites", hdr: api, body: string(b)})
	if res.StatusCode != 200 {
		t.Fatalf("invite: %d %s", res.StatusCode, body)
	}
	var inv struct{ Token string }
	_ = json.Unmarshal([]byte(body), &inv)

	lan := browser(t)
	res, _ = send(t, lan, req{method: "POST", url: n.URL + "/invite/" + inv.Token, hdr: form, body: "password=password9&confirm=password8"})
	if res.StatusCode != 400 {
		t.Fatalf("mismatched passwords: %d", res.StatusCode)
	}
	res, _ = send(t, lan, req{method: "POST", url: n.URL + "/invite/" + inv.Token, hdr: form, body: "password=password9&confirm=password9"})
	if res.StatusCode != 303 {
		t.Fatalf("accept: %d", res.StatusCode)
	}
	for _, c := range res.Cookies() {
		u, _ := url.Parse(n.URL)
		lan.Jar.SetCookies(u, []*http.Cookie{c})
	}
	if res, _ := send(t, nil, req{method: "GET", url: n.URL + "/invite/" + inv.Token}); res.StatusCode != 404 {
		t.Errorf("used invite: %d", res.StatusCode)
	}

	// lan sees only the granted folders.
	_, body = send(t, lan, req{method: "GET", url: n.URL + "/?json"})
	if !strings.Contains(body, `"Photos"`) || !strings.Contains(body, `"Movies"`) || strings.Contains(body, "Secret") {
		t.Errorf("root listing: %s", body)
	}
	if _, body := send(t, lan, req{method: "GET", url: n.URL + "/Movies/?json"}); strings.Contains(body, "s-link") {
		t.Error("the listing shows a link into a folder lan cannot see")
	}
	_, body = send(t, lan, req{method: "GET", url: n.URL + "/?json&q=s"})
	if strings.Contains(body, "Secret") || strings.Contains(body, "s.txt") {
		t.Errorf("search leaks: %s", body)
	}
	checks := []struct {
		method, path, body string
		hdr                map[string]string
		want               int
	}{
		{"GET", "/Secret/s.txt", "", nil, 404},
		{"GET", "/Secret/?json", "", nil, 404},
		{"GET", "/Photos/secret-link/s.txt", "", nil, 404},
		{"GET", "/Photos/secret-link/?json", "", nil, 404},
		{"PUT", "/Photos/secret-link/w.txt", "x", nil, 404},
		{"GET", "/Movies/s-link.txt", "", nil, 404},
		{"GET", "/?zip", "", nil, 403},
		{"GET", "/Movies/m.mp4", "", nil, 200},
		{"PUT", "/Movies/new.txt", "x", nil, 403},
		{"DELETE", "/Movies/m.mp4", "", nil, 403},
		{"PUT", "/Secret/x", "x", nil, 404},
		{"PUT", "/Photos/b.jpg", "hello", nil, 201},
		{"PUT", "/Photos/big.bin", strings.Repeat("x", 2000), nil, 507},
		{"PUT", "/Photos/other.jpg", "x", map[string]string{"X-Syncem-User": "someone-else"}, 412},
		{"HEAD", "/Photos/other.jpg", "", map[string]string{"X-Syncem-User": "lan"}, 404},
		{"DELETE", "/Photos", "", nil, 403},
		{"MOVE", "/Photos/b.jpg", "", map[string]string{"Destination": n.URL + "/Secret/b.jpg"}, 404},
		{"MOVE", "/Photos/b.jpg", "", map[string]string{"Destination": n.URL + "/Photos/c.jpg"}, 201},
		{"GET", "/api/admin/users", "", nil, 403},
	}
	for _, c := range checks {
		res, _ := send(t, lan, req{method: c.method, url: n.URL + c.path, body: c.body, hdr: c.hdr})
		if res.StatusCode != c.want {
			t.Errorf("lan %s %s = %d, want %d", c.method, c.path, res.StatusCode, c.want)
		}
	}
	// Uploads at the same time cannot share the room left under the quota.
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			send(t, lan, req{method: "PUT", url: fmt.Sprintf("%s/Photos/p%d.bin", n.URL, i), body: strings.Repeat("p", 300)})
		}()
	}
	wg.Wait()
	var used int64
	_ = filepath.WalkDir(filepath.Join(n.Root, "Photos"), func(_ string, d fs.DirEntry, _ error) error {
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			used += info.Size()
		}
		return nil
	})
	if used > 1024 {
		t.Errorf("parallel uploads filled Photos to %d bytes, quota 1024", used)
	}
	for i := range 8 {
		_ = os.Remove(filepath.Join(n.Root, "Photos", fmt.Sprintf("p%d.bin", i)))
	}
	if _, err := os.Stat(filepath.Join(n.Root, "Photos", "big.bin")); err == nil {
		t.Error("an upload over quota was kept")
	}

	// A scoped agent token reaches only its folder, read-only.
	res, body = send(t, lan, req{method: "POST", url: n.URL + "/api/me/tokens", hdr: api,
		body: `{"name":"bot","scope":{"node_id":"` + n.App.NodeID + `","path":"Photos","access":"read"}}`})
	var tok struct{ Token string }
	_ = json.Unmarshal([]byte(body), &tok)
	if res.StatusCode != 200 || tok.Token == "" {
		t.Fatalf("agent token: %d %s", res.StatusCode, body)
	}
	if res, _ := send(t, nil, req{method: "GET", url: n.URL + "/Photos/c.jpg", bearer: tok.Token}); res.StatusCode != 200 {
		t.Errorf("scoped read: %d", res.StatusCode)
	}
	if res, _ := send(t, nil, req{method: "PUT", url: n.URL + "/Photos/z.jpg", body: "x", bearer: tok.Token}); res.StatusCode != 403 {
		t.Errorf("scoped write: %d", res.StatusCode)
	}
	if res, _ := send(t, nil, req{method: "GET", url: n.URL + "/Movies/m.mp4", bearer: tok.Token}); res.StatusCode != 404 {
		t.Errorf("scoped outside: %d", res.StatusCode)
	}
	// It cannot manage the account: no new tokens, no ending other sessions.
	for _, c := range []req{
		{method: "POST", url: n.URL + "/api/me/tokens", hdr: api, body: `{"name":"copy"}`, bearer: tok.Token},
		{method: "GET", url: n.URL + "/api/me/sessions", hdr: api, bearer: tok.Token},
		{method: "POST", url: n.URL + "/api/me/password", hdr: api, body: `{"old":"password9","new":"password7"}`, bearer: tok.Token},
	} {
		if res, _ := send(t, nil, c); res.StatusCode != 403 {
			t.Errorf("scoped %s %s: %d", c.method, c.url, res.StatusCode)
		}
	}

	// WebDAV: the user name and a token as the password; the listing is filtered.
	res, body = send(t, nil, req{method: "PROPFIND", url: n.URL + "/dav/", hdr: map[string]string{"Depth": "1"}, basic: [2]string{"lan", tok.Token}})
	if res.StatusCode != 207 || !strings.Contains(body, "Photos") || strings.Contains(body, "Secret") || strings.Contains(body, "Movies") {
		t.Errorf("dav propfind: %d %s", res.StatusCode, body)
	}
	if res, _ := send(t, nil, req{method: "PROPFIND", url: n.URL + "/dav/", basic: [2]string{"lan", "wrong"}}); res.StatusCode != 401 || !strings.HasPrefix(res.Header.Get("WWW-Authenticate"), "Basic") {
		t.Errorf("dav without credentials: %d %q", res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}
	if res, body = send(t, lan, req{method: "POST", url: n.URL + "/api/me/tokens", hdr: api, body: `{"kind":"mount"}`}); res.StatusCode != 200 {
		t.Fatalf("mount token: %d %s", res.StatusCode, body)
	}
	_ = json.Unmarshal([]byte(body), &tok)
	if res, _ := send(t, nil, req{method: "PUT", url: n.URL + "/dav/Photos/d.txt", body: "dav", basic: [2]string{"lan", tok.Token}}); res.StatusCode != 201 {
		t.Errorf("dav put: %d", res.StatusCode)
	}
	if res, _ := send(t, nil, req{method: "PUT", url: n.URL + "/dav/Photos/big", body: strings.Repeat("x", 2000), basic: [2]string{"lan", tok.Token}}); res.StatusCode != 507 {
		t.Errorf("dav put over quota: %d", res.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(n.Root, "Photos", "big")); err == nil {
		t.Error("a WebDAV upload over quota was kept")
	}
	// A chunked upload declares no size: going over the quota half way keeps the file it replaces.
	chunked, _ := http.NewRequest("PUT", n.URL+"/dav/Photos/d.txt", io.MultiReader(strings.NewReader(strings.Repeat("y", 2000))))
	chunked.SetBasicAuth("lan", tok.Token)
	if res, err := http.DefaultClient.Do(chunked); err != nil || res.StatusCode < 400 {
		t.Errorf("chunked dav put over quota: %v %v", res, err)
	}
	if b, err := os.ReadFile(filepath.Join(n.Root, "Photos", "d.txt")); err != nil || string(b) != "dav" {
		t.Errorf("file replaced by a failed upload: %q %v", b, err)
	}
	// An upload cut off half way also keeps the old file.
	conn, err := net.Dial("tcp", strings.TrimPrefix(n.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(conn, "PUT /dav/Photos/d.txt HTTP/1.1\r\nHost: x\r\nAuthorization: Basic %s\r\nContent-Length: 100\r\n\r\npartial",
		base64.StdEncoding.EncodeToString([]byte("lan:"+tok.Token)))
	time.Sleep(100 * time.Millisecond)
	conn.Close()
	apptest.WaitFor(t, "the cut-off upload to end", func() bool {
		entries, _ := os.ReadDir(filepath.Join(n.Root, "Photos"))
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".syncem-upload-") {
				return false
			}
		}
		return true
	})
	if b, err := os.ReadFile(filepath.Join(n.Root, "Photos", "d.txt")); err != nil || string(b) != "dav" {
		t.Errorf("file replaced by a cut-off upload: %q %v", b, err)
	}
	// A copy over the quota onto an existing file is refused before the file is removed.
	if res, _ := send(t, boss, req{method: "PUT", url: n.URL + "/Photos/big900", body: strings.Repeat("b", 900)}); res.StatusCode != 201 {
		t.Fatalf("admin upload: %d", res.StatusCode)
	}
	res, _ = send(t, nil, req{method: "COPY", url: n.URL + "/dav/Photos/big900", basic: [2]string{"lan", tok.Token},
		hdr: map[string]string{"Destination": n.URL + "/dav/Photos/d.txt", "Overwrite": "T"}})
	if res.StatusCode != 507 {
		t.Errorf("dav copy over quota: %d", res.StatusCode)
	}
	if b, err := os.ReadFile(filepath.Join(n.Root, "Photos", "d.txt")); err != nil || string(b) != "dav" {
		t.Errorf("file removed by a copy over quota: %q %v", b, err)
	}
	send(t, boss, req{method: "DELETE", url: n.URL + "/Photos/big900"})
	// Moving a file lan may not move onto one they may replace keeps the destination.
	res, _ = send(t, nil, req{method: "MOVE", url: n.URL + "/dav/Movies/m.mp4", basic: [2]string{"lan", tok.Token},
		hdr: map[string]string{"Destination": n.URL + "/dav/Photos/d.txt", "Overwrite": "T"}})
	if res.StatusCode != 403 {
		t.Errorf("dav move of a read-only file: %d", res.StatusCode)
	}
	if b, err := os.ReadFile(filepath.Join(n.Root, "Photos", "d.txt")); err != nil || string(b) != "dav" {
		t.Errorf("file removed by a refused move: %q %v", b, err)
	}
	if res, _ := send(t, nil, req{method: "MKCOL", url: n.URL + "/dav/Secret/x", basic: [2]string{"lan", tok.Token}}); res.StatusCode < 400 {
		t.Errorf("dav mkcol outside: %d", res.StatusCode)
	}
	if res, _ := send(t, nil, req{method: "GET", url: n.URL + "/dav/Photos/d.txt", basic: [2]string{"lan", tok.Token}}); res.Header.Get("Content-Security-Policy") != "sandbox" {
		t.Errorf("dav read without sandbox: %q", res.Header.Get("Content-Security-Policy"))
	}
	for _, p := range []string{"/dav/Secret/s.txt", "/dav/Photos/secret-link/s.txt", "/dav/Movies/s-link.txt"} {
		if res, _ := send(t, nil, req{method: "GET", url: n.URL + p, basic: [2]string{"lan", tok.Token}}); res.StatusCode != 404 {
			t.Errorf("dav read outside %s: %d", p, res.StatusCode)
		}
	}

	// Locking lan ends every session at once.
	var users struct{ Users []control.UserInfo }
	_, body = send(t, boss, req{method: "GET", url: n.URL + "/api/admin/users"})
	_ = json.Unmarshal([]byte(body), &users)
	lanID := ""
	for _, u := range users.Users {
		if u.Name == "lan" {
			lanID = u.ID
		}
	}
	if res, body := send(t, boss, req{method: "PATCH", url: n.URL + "/api/admin/users/" + lanID, hdr: api, body: `{"locked":true}`}); res.StatusCode != 204 {
		t.Fatalf("lock: %d %s", res.StatusCode, body)
	}
	if res, _ := send(t, lan, req{method: "GET", url: n.URL + "/?json"}); res.StatusCode != 401 {
		t.Errorf("locked user still in: %d", res.StatusCode)
	}
	if res, _ := send(t, nil, req{method: "GET", url: n.URL + "/Photos/c.jpg", bearer: tok.Token}); res.StatusCode != 401 {
		t.Errorf("locked user's token still works: %d", res.StatusCode)
	}
}

func TestCluster(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	laptop := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t), Name: "Laptop"})
	lapID := laptop.App.NodeID
	if laptop.App.Member == nil || lapID == pc.App.NodeID {
		t.Fatal("the laptop did not join as a member")
	}
	// The control learns the laptop's address from its heartbeat.
	apptest.WaitFor(t, "laptop address", func() bool {
		n, ok := pc.App.Control.Policy().Node(lapID)
		return ok && len(n.Addrs) > 0 && n.Addrs[0].URL == laptop.URL && n.Name == "Laptop"
	})

	// Grant lan read-write on the laptop's Drop folder.
	ctrl := pc.App.Control
	tok, _, err := ctrl.CreateInvite(control.InviteSpec{Name: "lan", Grants: []policy.Grant{{NodeID: lapID, Path: "Drop", Access: policy.Write}}})
	if err != nil {
		t.Fatal(err)
	}
	lanUser, err := ctrl.AcceptInvite(tok, "password9")
	if err != nil {
		t.Fatal(err)
	}
	// The laptop makes the granted folder, so lan has somewhere to open and upload.
	apptest.WaitFor(t, "the granted folder on the laptop", func() bool {
		info, err := os.Stat(filepath.Join(laptop.Root, "Drop"))
		return err == nil && info.IsDir()
	})

	// The CLI logs in through the laptop: it points at the control.
	res, body := send(t, nil, req{method: "POST", url: laptop.URL + "/api/token", basic: [2]string{"lan", "password9"}})
	if res.StatusCode != 409 || !strings.Contains(body, pc.URL) {
		t.Fatalf("token on a member: %d %s", res.StatusCode, body)
	}
	// The CLI client finds the control without sending the password to the laptop.
	var sawPassword atomic.Bool
	target, _ := url.Parse(laptop.URL)
	proxy := httputil.NewSingleHostReverseProxy(target)
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			sawPassword.Store(true)
		}
		proxy.ServeHTTP(w, r)
	}))
	defer front.Close()
	cl, err := client.New(front.URL, "", http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	if tok, err := cl.Login(t.Context(), "lan", "password9"); err != nil || tok == "" {
		t.Fatalf("cli login through the laptop: %v", err)
	}
	if sawPassword.Load() {
		t.Error("the laptop received the password")
	}
	lanTok := token(t, pc.URL, "lan", "password9")
	apptest.WaitFor(t, "session on the laptop", func() bool {
		res, _ := send(t, nil, req{method: "PUT", url: laptop.URL + "/Drop/x.txt", body: "hi", bearer: lanTok})
		return res.StatusCode == 201
	})
	if b, _ := os.ReadFile(filepath.Join(laptop.Root, "Drop", "x.txt")); string(b) != "hi" {
		t.Fatalf("file on the laptop = %q", b)
	}
	// lan sees the laptop, not the PC.
	_, body = send(t, nil, req{method: "GET", url: pc.URL + "/api/nodes", bearer: lanTok})
	if !strings.Contains(body, lapID) || strings.Contains(body, `"id":"`+pc.App.NodeID+`"`) {
		t.Errorf("nodes for lan: %s", body)
	}
	// The PC's page offers lan the machines they can see, rather than a bare 404.
	res, body = send(t, nil, req{method: "GET", url: pc.URL + "/", bearer: lanTok, hdr: map[string]string{"Accept": "text/html"}})
	_, enc, _ := strings.Cut(body, `<template id="index-data">`)
	enc, _, _ = strings.Cut(enc, "<")
	page, _ := base64.StdEncoding.DecodeString(enc)
	if res.StatusCode != 200 || !strings.Contains(string(page), `"elsewhere":true`) || !strings.Contains(string(page), `"paths":[]`) {
		t.Errorf("PC page for lan: %d %s", res.StatusCode, page)
	}
	if res, _ := send(t, nil, req{method: "GET", url: pc.URL + "/?json", bearer: lanTok}); res.StatusCode != 404 {
		t.Errorf("lan on the PC: %d", res.StatusCode)
	}

	// Browser login on the control is handed to the laptop through the URL fragment.
	c := browser(t)
	res, body = send(t, c, req{method: "GET", url: laptop.URL + "/login?next=/Drop/"})
	if res.StatusCode != 200 || !strings.Contains(body, "data-controls=\"[&#34;"+pc.URL) {
		t.Fatalf("laptop login page: %d, no control addresses in %s", res.StatusCode, body)
	}
	res, err = c.PostForm(pc.URL+"/login", url.Values{"user": {"lan"}, "password": {"password9"}, "to": {laptop.URL}, "next": {"/Drop/"}})
	if err != nil {
		t.Fatal(err)
	}
	loc := res.Header.Get("Location")
	if res.StatusCode != 303 || !strings.HasPrefix(loc, laptop.URL+"/__syncem/handoff#") {
		t.Fatalf("handoff redirect: %d %s", res.StatusCode, loc)
	}
	u, _ := url.Parse(loc)
	frag, _ := url.ParseQuery(u.Fragment)
	if frag.Get("n") != "/Drop/" {
		t.Errorf("next = %q", frag.Get("n"))
	}
	hb, _ := json.Marshal(map[string]string{"token": frag.Get("t")})
	// Like handoff.js, retry while the new session has not reached the laptop's policy.
	apptest.WaitFor(t, "session on the laptop", func() bool {
		res, _ := send(t, c, req{method: "POST", url: laptop.URL + "/api/session", hdr: api, body: string(hb)})
		return res.StatusCode == 204
	})
	if res, body := send(t, c, req{method: "GET", url: laptop.URL + "/Drop/?json"}); res.StatusCode != 200 || !strings.Contains(body, "x.txt") {
		t.Errorf("browser on the laptop: %d %s", res.StatusCode, body)
	}
	// The page can carry its own login onward, but a forged token is refused.
	if res, body := send(t, c, req{method: "GET", url: laptop.URL + "/api/handoff", hdr: api}); res.StatusCode != 200 || !strings.Contains(body, frag.Get("t")) {
		t.Errorf("handoff token: %d", res.StatusCode)
	}
	if res, _ := send(t, nil, req{method: "POST", url: laptop.URL + "/api/session", hdr: api, body: `{"token":"v2.e30.bad"}`}); res.StatusCode != 401 {
		t.Errorf("forged handoff: %d", res.StatusCode)
	}
	// Logging out on the laptop ends that very session on the control.
	if res, _ := send(t, c, req{method: "DELETE", url: laptop.URL + "/api/session", hdr: api}); res.StatusCode != 204 {
		t.Errorf("logout on the laptop: %d", res.StatusCode)
	}
	if res, _ := send(t, nil, req{method: "GET", url: pc.URL + "/api/me", hdr: api, bearer: frag.Get("t")}); res.StatusCode != 401 {
		t.Errorf("session after logout on the laptop: %d", res.StatusCode)
	}

	// Revoking on the control reaches the laptop within seconds.
	yes := true
	if err := ctrl.UpdateUser(lanUser.ID, control.UserUpdate{Locked: &yes}); err != nil {
		t.Fatal(err)
	}
	apptest.WaitFor(t, "revocation on the laptop", func() bool {
		res, _ := send(t, nil, req{method: "GET", url: laptop.URL + "/Drop/?json", bearer: lanTok})
		return res.StatusCode == 401
	})

	// The laptop keeps serving from its cached policy while the control is away,
	// and a removed laptop lets nobody in.
	adminTok := token(t, pc.URL, apptest.Admin, apptest.Password)
	apptest.WaitFor(t, "admin session on the laptop", func() bool {
		res, _ := send(t, nil, req{method: "GET", url: laptop.URL + "/?json", bearer: adminTok})
		return res.StatusCode == 200
	})
	if err := ctrl.RemoveNode(lapID); err != nil {
		t.Fatal(err)
	}
	apptest.WaitFor(t, "removal on the laptop", func() bool { return laptop.App.Member.Removed() })
	if res, _ := send(t, nil, req{method: "GET", url: laptop.URL + "/?json", bearer: adminTok}); res.StatusCode != 401 {
		t.Errorf("removed laptop still serves: %d", res.StatusCode)
	}
}

func TestMemberRelayFromJoinAndAdminOverride(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	pairing := relay.Pairing{Addr: "localhost:1", Fingerprint: strings.Repeat("0", 64), Secret: "test-relay-secret"}
	code := pairing.Encode()
	settings := pc.App.Runtime.Settings()
	settings.RelayCode, settings.RelayHost = code, "pc.example.invalid"
	if _, err := pc.App.Runtime.Update(settings); err != nil {
		t.Fatal(err)
	}
	member := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t), Name: "Laptop"})
	peer := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t), Name: "Desk"})
	if got := peer.App.Member.Policy().RelayName; got != "desk.example.invalid" {
		t.Fatalf("peer received the wrong relay name: %q", got)
	}
	memberSettings := member.App.Runtime.Settings()
	if memberSettings.RelayHost != "" || !strings.Contains(memberSettings.RelayNote, "laptop.example.invalid") {
		t.Fatalf("join should skip the claim and identify the missing record: host=%q note=%q", memberSettings.RelayHost, memberSettings.RelayNote)
	}
	tok := token(t, pc.URL, apptest.Admin, apptest.Password)
	res, body := send(t, nil, req{method: "GET", url: pc.URL + "/api/admin/nodes", bearer: tok})
	if res.StatusCode != 200 || !strings.Contains(body, `"relay_name":"laptop.example.invalid"`) || strings.Contains(body, code) {
		t.Fatalf("admin node list did not show the inherited name without the secret: %d %s", res.StatusCode, body)
	}
	apptest.WaitFor(t, "admin session on the member", func() bool {
		res, _ := send(t, nil, req{method: "GET", url: member.URL + "/api/me", bearer: tok})
		return res.StatusCode == http.StatusOK
	})
	res, body = send(t, nil, req{method: "GET", url: member.URL + "/api/node/access", bearer: tok})
	if res.StatusCode != 200 || !strings.Contains(body, memberSettings.RelayNote) {
		t.Fatalf("Access API did not report the skipped claim: %d %s", res.StatusCode, body)
	}
	endpoint := pc.URL + "/api/admin/nodes/" + member.App.NodeID + "/relay-name"
	setName := func(name string) (*http.Response, string) {
		return send(t, nil, req{method: "PUT", url: endpoint, hdr: map[string]string{"X-Syncem": "1"}, body: fmt.Sprintf(`{"relay_name":%q}`, name), bearer: tok})
	}
	if res, body := setName("https://localhost"); res.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid relay name: %d %s", res.StatusCode, body)
	}
	if res, body := setName("desk.example.invalid"); res.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate relay name: %d %s", res.StatusCode, body)
	}
	res, body = setName("localhost")
	if res.StatusCode != 200 {
		t.Fatalf("set relay name: %d %s", res.StatusCode, body)
	}
	apptest.WaitFor(t, "member relay override", func() bool {
		s := member.App.Runtime.Settings()
		return s.RelayHost == "localhost" && s.RelayCode == code && s.RelayNote == ""
	})

	pairing.Secret = "rotated-relay-secret"
	rotated := pairing.Encode()
	settings.RelayCode = rotated
	if _, err := pc.App.Runtime.Update(settings); err != nil {
		t.Fatal(err)
	}
	// Wake the policy poll without waiting for its timeout: the addresses did not change.
	if res, body := setName("localhost"); res.StatusCode != http.StatusOK {
		t.Fatalf("republish relay assignment: %d %s", res.StatusCode, body)
	}
	apptest.WaitFor(t, "rotated pairing saved for the same member hostname", func() bool {
		b, err := os.ReadFile(filepath.Join(member.StateDir, "access.json"))
		return err == nil && bytes.Contains(b, []byte(rotated)) && !bytes.Contains(b, []byte(code))
	})

	pairing.Addr = "192.0.2.1:1"
	settings.RelayCode = pairing.Encode()
	if _, err := pc.App.Runtime.Update(settings); err != nil {
		t.Fatal(err)
	}
	apptest.WaitFor(t, "DNS check on relay address change", func() bool {
		s := member.App.Runtime.Settings()
		return s.RelayHost == "localhost" && s.RelayCode == rotated && strings.Contains(s.RelayNote, "point DNS for localhost to 192.0.2.1")
	})
}

func TestAccessSettingsAndCheck(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	tok := token(t, n.URL, apptest.Admin, apptest.Password)
	res, body := send(t, nil, req{method: "PUT", url: n.URL + "/api/node/access", hdr: api, bearer: tok, body: `{"name":"","domain":""}`})
	if res.StatusCode != 400 || !strings.Contains(body, languageText("cần có tên", "The device needs a name.")) {
		t.Errorf("empty name: %d %s", res.StatusCode, body)
	}
	res, body = send(t, nil, req{method: "PUT", url: n.URL + "/api/node/access", hdr: api, bearer: tok, body: `{"name":"Nhà","extra":["http://127.0.0.2:1"]}`})
	if res.StatusCode != 200 {
		t.Fatalf("save: %d %s", res.StatusCode, body)
	}
	if got, _ := n.App.Control.Policy().Node(n.App.NodeID); got.Name != "Nhà" || len(got.Addrs) != 2 {
		t.Errorf("own node after save: %+v", got)
	}
	stale := `{"name":"Văn phòng","base":{"name":"Cũ"}}`
	if res, body := send(t, nil, req{method: "PUT", url: n.URL + "/api/node/access", hdr: api, bearer: tok, body: stale}); res.StatusCode != 409 {
		t.Errorf("save from a stale copy: %d %s", res.StatusCode, body)
	}
	current := `{"name":"Văn phòng","extra":["http://127.0.0.2:1"],"base":{"name":"Nhà","extra":["http://127.0.0.2:1"]}}`
	if res, body := send(t, nil, req{method: "PUT", url: n.URL + "/api/node/access", hdr: api, bearer: tok, body: current}); res.StatusCode != 200 {
		t.Errorf("save from the current copy: %d %s", res.StatusCode, body)
	}
	if got, _ := n.App.Control.Policy().Node(n.App.NodeID); got.Name != "Văn phòng" {
		t.Errorf("own node after second save: %+v", got)
	}
	res, body = send(t, nil, req{method: "POST", url: n.URL + "/api/node/check", hdr: api, bearer: tok})
	var check struct {
		Results []struct {
			URL string
			OK  bool
		}
	}
	_ = json.Unmarshal([]byte(body), &check)
	ok := map[string]bool{}
	for _, r := range check.Results {
		ok[r.URL] = r.OK
	}
	if res.StatusCode != 200 || len(check.Results) != 2 || !ok[n.URL] || ok["http://127.0.0.2:1"] {
		t.Errorf("check: %d %s", res.StatusCode, body)
	}
}

func TestAccessPatchKeepsPairingPrivate(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	tok := token(t, n.URL, apptest.Admin, apptest.Password)
	endpoint := n.URL + "/api/node/access"
	code := (relay.Pairing{Addr: "127.0.0.1:1", Fingerprint: strings.Repeat("0", 64), Secret: strings.Repeat("s", 32)}).Encode()
	access := func(body string) (int, string) {
		t.Helper()
		method := "PATCH"
		if body == "" {
			method = "GET"
		}
		r, text := send(t, nil, req{method: method, url: endpoint, hdr: api, bearer: tok, body: body})
		return r.StatusCode, text
	}
	version := func(body string) string {
		t.Helper()
		var a struct {
			Revision string `json:"revision"`
		}
		if err := json.Unmarshal([]byte(body), &a); err != nil || a.Revision == "" {
			t.Fatalf("missing revision: %s", body)
		}
		return a.Revision
	}
	_, body := access("")
	before := version(body)
	status, body := access(fmt.Sprintf(`{"revision":%q,"relay_host":"desk.example.test","relay_code":%q}`, before, code))
	if status != 200 || strings.Contains(body, code) || strings.Contains(body, `"relay_code"`) || !strings.Contains(body, "127.0.0.1:1") {
		t.Fatalf("relay save should expose the endpoint but not the code: %d %s", status, body)
	}
	if strings.Contains(body, `"relay_warning":true`) {
		t.Fatalf("relay should get a grace period after save: %s", body)
	}
	if status, _ := access(fmt.Sprintf(`{"revision":%q,"name":"Stale"}`, before)); status != 409 {
		t.Fatalf("stale patch: %d", status)
	}
	_, body = access("")
	if strings.Contains(body, code) || strings.Contains(body, `"relay_code"`) {
		t.Fatalf("GET returned the pairing code: %s", body)
	}
	status, body = access(fmt.Sprintf(`{"revision":%q,"extra":["http://127.0.0.2:7460"]}`, version(body)))
	if got := n.App.Runtime.Settings(); status != 200 || got.RelayCode != code || len(got.Extra) != 1 {
		t.Fatalf("address save should preserve the relay: %d %s", status, body)
	}
}

func TestPingIsOpenToOtherOrigins(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	res, body := send(t, nil, req{method: "GET", url: n.URL + "/__syncem/ping"})
	if res.StatusCode != 200 || res.Header.Get("Access-Control-Allow-Origin") != "*" || !bytes.Contains([]byte(body), []byte(n.App.NodeID)) {
		t.Errorf("ping: %d %q %s", res.StatusCode, res.Header.Get("Access-Control-Allow-Origin"), body)
	}
}

func TestLegacyLoginStartup(t *testing.T) {
	for _, tc := range []struct {
		name  string
		seed  bool
		scope string
	}{
		{"existing user install", true, "user"},
		{"existing system install", true, "system"},
		{"first start", false, "user"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, state := t.TempDir(), t.TempDir()
			if tc.seed {
				ctrl, err := control.Open(filepath.Join(state, "control.json"), "test", time.Now)
				if err != nil {
					t.Fatal(err)
				}
				if seeded, err := ctrl.Seed("admin", "current-password"); err != nil || !seeded {
					t.Fatalf("seed first admin: %v", err)
				}
			}
			env := map[string]string{
				"HOME": home, "SYNCEM_STATE_DIR": state, "SYNCEM_ADDR": "127.0.0.1:0",
				"SYNCEM_USER": "old-login", "SYNCEM_PASSWORD": "old-password",
			}
			wantPath := filepath.Join(home, ".config", "syncem", "server.env")
			wantCommand := "syncem setup"
			if tc.scope == "system" {
				env["STATE_DIRECTORY"] = "/var/lib/syncem"
				delete(env, "SYNCEM_USER")
				wantPath, wantCommand = "/etc/syncem/syncem.env", "sudo syncem setup"
			}
			cfg, err := config.LoadServer(nil, func(key string) string { return env[key] }, io.Discard)
			if err != nil {
				t.Fatal(err)
			}
			var logs bytes.Buffer
			a, err := app.New(t.Context(), cfg, slog.New(slog.NewTextHandler(&logs, nil)), "test")
			if err != nil {
				t.Fatal(err)
			}
			a.Close()
			out := logs.String()
			if strings.Contains(out, "old-password") || (tc.seed && strings.Contains(out, "old-login")) {
				t.Fatal("startup logged legacy credentials")
			}
			if tc.seed {
				if strings.Count(out, "level=WARN msg=\"SYNCEM_PASSWORD") != 1 || !strings.Contains(out, wantPath) || !strings.Contains(out, wantCommand) {
					t.Fatalf("expected one legacy login warning with file and command: %s", out)
				}
			} else if a.Control.NeedsSetup() || strings.Contains(out, "level=WARN msg=\"SYNCEM_PASSWORD") {
				t.Fatalf("first start did not import the admin cleanly: %s", out)
			}
		})
	}
}

func TestLegacyCredentialsThatBreakTheRules(t *testing.T) {
	n := apptest.Start(t, apptest.Options{Legacy: [2]string{"Me", "secret"}})
	if _, err := os.Stat(filepath.Join(n.StateDir, "setup-code")); err != nil {
		t.Fatalf("no setup code after a refused import: %v", err)
	}
	if res, body := send(t, nil, req{method: "GET", url: n.URL + "/setup"}); res.StatusCode != http.StatusOK || !strings.Contains(body, `name="user"`) {
		t.Fatalf("setup page: %d", res.StatusCode)
	}
}

// Joining another cluster from the setup page needs this machine's setup code,
// so whoever reaches a fresh machine first cannot take it over.
func TestSetupJoinNeedsSetupCode(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	fresh := apptest.Start(t, apptest.Options{NoAdmin: true})
	form := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	join := url.Values{"action": {"join"}, "join_code": {pc.JoinCode(t)}, "code": {"wrong"}}
	res, body := send(t, nil, req{method: "POST", url: fresh.URL + "/setup", hdr: form, body: join.Encode()})
	if res.StatusCode != 400 || !strings.Contains(body, languageText("Mã thiết lập", "This device&#39;s setup code is incorrect.")) {
		t.Fatalf("join with a wrong setup code: %d %s", res.StatusCode, body)
	}
	if _, err := os.Stat(filepath.Join(fresh.StateDir, "node.json")); err == nil {
		t.Fatal("joined without the setup code")
	}
	code, err := os.ReadFile(filepath.Join(fresh.StateDir, "setup-code"))
	if err != nil {
		t.Fatal(err)
	}
	join.Set("code", strings.TrimSpace(string(code)))
	if res, body := send(t, nil, req{method: "POST", url: fresh.URL + "/setup", hdr: form, body: join.Encode()}); res.StatusCode != 200 {
		t.Fatalf("join with the setup code: %d %s", res.StatusCode, body)
	}
}
