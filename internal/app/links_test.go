package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/testbrowser"
)

func TestPublicLinkOption(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	ctrl := pc.App.Control
	inv, _, err := ctrl.CreateInvite(control.InviteSpec{Name: "kim", Grants: []policy.Grant{{NodeID: pc.App.NodeID, Path: "Share", Access: policy.Read}}})
	if err != nil {
		t.Fatal(err)
	}
	kim, err := ctrl.AcceptInvite(inv, "password9")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pc.Root, "Share"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pc.Root, "Share", "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	kimTok := token(t, pc.URL, "kim", "password9")
	create := func() (int, string) {
		res, body := send(t, nil, req{method: "POST", url: pc.URL + "/api/links", body: `{"path":"/Share/a.txt"}`, hdr: api, bearer: kimTok})
		return res.StatusCode, body
	}

	// linkable reports which listed entries the file browser offers a public link for.
	linkable := func(dir string) map[string]bool {
		_, body := send(t, nil, req{method: "GET", url: pc.URL + dir + "?json", bearer: kimTok})
		var v struct {
			Paths []struct {
				Name string
				Link bool
			}
		}
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			t.Fatalf("list %s: %v %s", dir, err, body)
		}
		out := map[string]bool{}
		for _, p := range v.Paths {
			out[p.Name] = p.Link
		}
		return out
	}

	// Off by default: a read grant is not enough.
	if status, body := create(); status != 403 {
		t.Fatalf("create without the option: %d %s", status, body)
	}
	if got := linkable("/Share/"); got["a.txt"] {
		t.Errorf("listing offers a link without the option: %v", got)
	}
	// An admin turns the option on through the Users API.
	adminTok := token(t, pc.URL, apptest.Admin, apptest.Password)
	res, body := send(t, nil, req{method: "PUT", url: pc.URL + "/api/admin/users/" + kim.ID + "/grants", hdr: api, bearer: adminTok,
		body: `{"grants":[{"node_id":"` + pc.App.NodeID + `","path":"/Share","access":"read","links":true}]}`})
	if res.StatusCode != 204 {
		t.Fatalf("set grants: %d %s", res.StatusCode, body)
	}
	_, body = send(t, nil, req{method: "GET", url: pc.URL + "/api/admin/users", bearer: adminTok})
	if !strings.Contains(body, `"links":true`) {
		t.Fatalf("users do not show the option: %s", body)
	}
	if got := linkable("/Share/"); !got["a.txt"] {
		t.Errorf("listing does not offer a link under the option: %v", got)
	}
	if got := linkable("/"); !got["Share"] {
		t.Errorf("the granted folder itself is not linkable: %v", got)
	}
	// This test node has no address outsiders can open, so creating explains that.
	status, body := create()
	var v struct{ Error, Code string }
	_ = json.Unmarshal([]byte(body), &v)
	if status != 409 || v.Code != "no_public_address" || !strings.Contains(v.Error, "relay") {
		t.Fatalf("create without a public address: %d %s", status, body)
	}
	// Creating needs the CSRF header like every other API call.
	res, _ = send(t, nil, req{method: "POST", url: pc.URL + "/api/links", body: `{"path":"/Share/a.txt"}`, bearer: kimTok})
	if res.StatusCode != 403 {
		t.Errorf("create without X-Syncem: %d", res.StatusCode)
	}
	// Public pages need no login and answer an unknown link plainly.
	res, body = send(t, nil, req{method: "GET", url: pc.URL + "/__syncem/s/AAAAAAAAAAAAAAAAAAAAAAAA", hdr: map[string]string{"Accept": "text/html"}})
	if res.StatusCode != 410 || !strings.Contains(body, `data-share="gone"`) || res.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("unknown link: %d %v", res.StatusCode, res.Header)
	}
}

func TestPublicLinkEndToEnd(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC", Domain: "files.example.test"})
	if err := os.WriteFile(filepath.Join(pc.Root, "photo.jpg"), []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	adminTok := token(t, pc.URL, apptest.Admin, apptest.Password)
	res, body := send(t, nil, req{method: "POST", url: pc.URL + "/api/links", body: `{"path":"/photo.jpg","limit":1}`, hdr: api, bearer: adminTok})
	var v struct{ URL string }
	_ = json.Unmarshal([]byte(body), &v)
	if res.StatusCode != 200 || !strings.HasPrefix(v.URL, "https://files.example.test/__syncem/s/") {
		t.Fatalf("create: %d %s", res.StatusCode, body)
	}
	path := strings.TrimPrefix(v.URL, "https://files.example.test")
	// A visitor without an account, cookie or token.
	res, body = send(t, nil, req{method: "GET", url: pc.URL + path})
	if res.StatusCode != 200 || !strings.Contains(body, "photo.jpg") {
		t.Fatalf("visitor page: %d %s", res.StatusCode, body)
	}
	if res, body = send(t, nil, req{method: "GET", url: pc.URL + path + "/?download"}); res.StatusCode != 200 || body != "jpeg" {
		t.Fatalf("visitor download: %d %q", res.StatusCode, body)
	}
	if res, _ = send(t, nil, req{method: "GET", url: pc.URL + path + "/?download"}); res.StatusCode != 410 {
		t.Errorf("second download over a limit of one: %d", res.StatusCode)
	}
	_, body = send(t, nil, req{method: "GET", url: pc.URL + "/api/links", bearer: adminTok})
	if !strings.Contains(body, `"used":1`) || !strings.Contains(body, `"state":"used_up"`) {
		t.Errorf("links list: %s", body)
	}
}

// hostilePage tries what a shared page must not do and reports what worked.
const hostilePage = `<!DOCTYPE html><title>hostile</title><script>
(async () => {
  const got = [];
  const attempt = async (name, f) => { try { if (await f()) got.push(name); } catch {} };
  await attempt("cookie", () => { document.cookie; return true; });
  await attempt("storage", () => { localStorage.length; return true; });
  await attempt("parent", () => parent.document.title);
  await attempt("api", async () => (await fetch("/api/links", { credentials: "include" })).ok);
  await attempt("popup", () => open("/"));
  if (top === self) location.href = "/hijacked";
  await attempt("top", () => { top.location.href = "/hijacked"; return true; });
  setInterval(() => parent.postMessage("got:" + got, "*"), 50);
})();
</script>`

// hostileReport waits for the report of hostilePage, past the messages of share-frame.js.
const hostileReport = `new Promise((done) => addEventListener("message", (e) => typeof e.data === "string" && done(e.origin + " " + e.data)))`

func TestSharedHTMLIsShownIsolated(t *testing.T) {
	start := time.Now()
	var later atomic.Int64
	pc := apptest.Start(t, apptest.Options{Name: "PC", Domain: "files.example.test",
		Now: func() time.Time { return start.Add(time.Duration(later.Load())) }})
	if err := os.WriteFile(filepath.Join(pc.Root, "page.html"), []byte(hostilePage), 0o644); err != nil {
		t.Fatal(err)
	}
	adminTok := token(t, pc.URL, apptest.Admin, apptest.Password)
	share := func(body string) string {
		res, out := send(t, nil, req{method: "POST", url: pc.URL + "/api/links", body: body, hdr: api, bearer: adminTok})
		var v struct{ URL string }
		_ = json.Unmarshal([]byte(out), &v)
		if res.StatusCode != 200 {
			t.Fatalf("create: %d %s", res.StatusCode, out)
		}
		return pc.URL + strings.TrimPrefix(v.URL, "https://files.example.test")
	}
	ctx := testbrowser.New(t)
	// The viewer is signed in, so a page that could act as them would show it.
	if err := chromedp.Do(ctx, chromedp.Navigate(pc.URL+"/login"),
		chromedp.SetValue(chromedp.CSS(`input[name=user]`), apptest.Admin),
		chromedp.SetValue(chromedp.CSS(`input[name=password]`), apptest.Password),
		chromedp.Click(chromedp.CSS(`form button[type=submit]`)),
		chromedp.WaitVisible(chromedp.CSS(`.files`))); err != nil {
		t.Fatal(err)
	}
	link := share(`{"path":"/page.html"}`)
	for _, u := range []string{link, link + "/?view"} {
		if err := chromedp.Do(ctx, chromedp.Navigate(u), chromedp.WaitVisible(chromedp.CSS(`.share-bar a.go`))); err != nil {
			t.Fatalf("%s shows no page with a download button: %v", u, err)
		}
		got, err := chromedp.Run(ctx, chromedp.Evaluate[string](
			hostileReport, chromedp.EvalAwaitPromise))
		if err != nil {
			t.Fatal(err)
		}
		if got != "null got:" {
			t.Errorf("%s: the shared page reported %q, want an opaque origin that reached nothing", u, got)
		}
		at, err := chromedp.Run(ctx, chromedp.Evaluate[string](`location.pathname`))
		if err != nil || !strings.HasPrefix(at, "/__syncem/s/") {
			t.Errorf("%s: the viewer ended up at %q %v", u, at, err)
		}
	}

	// A view uses up a limit of one, and still includes the viewer's download.
	once := share(`{"path":"/page.html","limit":1}`)
	c := browser(t)
	frame := map[string]string{"Sec-Fetch-Dest": "iframe"}
	for range 2 {
		if res, body := send(t, c, req{method: "GET", url: once, hdr: map[string]string{"Accept-Language": "en"}}); res.StatusCode != 200 || !strings.Contains(body, "1 download left") {
			t.Fatalf("page: %d %q", res.StatusCode, body)
		}
		if res, body := send(t, c, req{method: "GET", url: once + "/?view", hdr: frame}); res.StatusCode != 200 || !strings.Contains(body, "<title>hostile</title>") {
			t.Fatalf("view: %d %q", res.StatusCode, body)
		}
	}
	if res, _ := send(t, nil, req{method: "GET", url: once + "/?view", hdr: frame}); res.StatusCode != 410 {
		t.Errorf("a second visitor's view over a limit of one: %d", res.StatusCode)
	}
	if res, body := send(t, c, req{method: "GET", url: once + "/?download"}); res.StatusCode != 200 || body != hostilePage || !strings.HasPrefix(res.Header.Get("Content-Disposition"), "attachment") {
		t.Errorf("download after the view: %d %q", res.StatusCode, body)
	}
	if res, _ := send(t, c, req{method: "GET", url: once + "/?download"}); res.StatusCode != 410 {
		t.Errorf("second download after the view: %d", res.StatusCode)
	}
	later.Store(int64(10 * time.Minute))
	if res, _ := send(t, c, req{method: "GET", url: once}); res.StatusCode != 410 {
		t.Errorf("page 10 minutes after the only view: %d", res.StatusCode)
	}
	c = browser(t)
	once = share(`{"path":"/page.html","limit":1}`)
	for i := range 12 {
		want := 200
		if i > 10 {
			want = 410
		}
		if res, _ := send(t, c, req{method: "GET", url: once + "/?view", hdr: frame}); res.StatusCode != want {
			t.Errorf("view %d with one cookie: %d, want %d", i+1, res.StatusCode, want)
		}
	}
	c = browser(t)
	once = share(`{"path":"/page.html","limit":1}`)
	send(t, c, req{method: "GET", url: once + "/?view", hdr: frame})
	if err := os.WriteFile(filepath.Join(pc.Root, "page.html"), []byte("replaced"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{once, once + "/?view", once + "/?download"} {
		if res, body := send(t, c, req{method: "GET", url: u, hdr: frame}); res.StatusCode != 410 {
			t.Errorf("%s after the viewed file was replaced: %d %q", strings.TrimPrefix(u, once), res.StatusCode, body)
		}
	}
}

func TestFolderHTMLIsShownIsolated(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	signsOut := `<script>setTimeout(() => {
  fetch("/api/session", { method: "DELETE", credentials: "include", headers: { "X-Syncem": "1" } }).catch(() => {});
  fetch("/login", { method: "POST", credentials: "include", mode: "no-cors", body: new URLSearchParams({ user: "u", password: "password1" }) }).catch(() => {});
  setTimeout(() => location.href = "/logout", 200);
}, 1000)</script>`
	if err := os.WriteFile(filepath.Join(pc.Root, "page.html"), []byte(hostilePage+signsOut), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx := testbrowser.New(t)
	if err := chromedp.Do(ctx, chromedp.Navigate(pc.URL+"/login"),
		chromedp.SetValue(chromedp.CSS(`input[name=user]`), apptest.Admin),
		chromedp.SetValue(chromedp.CSS(`input[name=password]`), apptest.Password),
		chromedp.Click(chromedp.CSS(`form button[type=submit]`)),
		chromedp.Click(chromedp.CSS(`.files .row-main`)),
		chromedp.WaitVisible(chromedp.CSS(`.viewer a[download]`))); err != nil {
		t.Fatalf("a click on the file shows no page with a download button: %v", err)
	}
	got, err := chromedp.Run(ctx, chromedp.Evaluate[string](
		hostileReport, chromedp.EvalAwaitPromise))
	if err != nil {
		t.Fatal(err)
	}
	if got != "null got:" {
		t.Errorf("the page reported %q, want an opaque origin that reached nothing", got)
	}
	after, err := chromedp.Run(ctx, chromedp.Evaluate[string](
		`new Promise((done) => setTimeout(async () => done(location.pathname + " " + (await fetch("/api/nodes")).status), 2500))`, chromedp.EvalAwaitPromise))
	if err != nil || after != "/ 200" {
		t.Errorf("after the page tried to sign the viewer out: %q %v, want the folder and a live session", after, err)
	}
	// WebKit sends the session with a sandboxed page's requests and takes cookies from the answers.
	c := browser(t)
	send(t, c, req{method: "POST", url: pc.URL + "/login", body: "user=u&password=" + apptest.Password, hdr: map[string]string{"Content-Type": "application/x-www-form-urlencoded"}})
	cross := map[string]string{"Sec-Fetch-Site": "cross-site", "Sec-Fetch-Dest": "image"}
	if res, _ := send(t, c, req{method: "GET", url: pc.URL + "/page.html", hdr: cross}); res.StatusCode != 401 {
		t.Errorf("a cross-site request with the session reads a file: %d", res.StatusCode)
	}
	if res, _ := send(t, c, req{method: "POST", url: pc.URL + "/login", body: "user=u&password=" + apptest.Password, hdr: map[string]string{"Content-Type": "application/x-www-form-urlencoded", "Sec-Fetch-Site": "cross-site", "Sec-Fetch-Dest": "empty"}}); len(res.Cookies()) != 0 {
		t.Errorf("a cross-site login sets %v", res.Cookies())
	}
	// A link can open /logout, so the page only offers to sign out.
	if res, _ := send(t, c, req{method: "GET", url: pc.URL + "/logout"}); res.StatusCode != 200 {
		t.Errorf("the logout page: %d", res.StatusCode)
	}
	if res, _ := send(t, c, req{method: "DELETE", url: pc.URL + "/api/session"}); res.StatusCode != 403 {
		t.Errorf("a logout without X-Syncem: %d", res.StatusCode)
	}
	if res, _ := send(t, c, req{method: "GET", url: pc.URL + "/api/nodes"}); res.StatusCode != 200 {
		t.Errorf("the session after these requests: %d", res.StatusCode)
	}
	// Without Sec-Fetch headers the server cannot tell the page's requests apart, so it may make none.
	res, _ := send(t, c, req{method: "GET", url: pc.URL + "/page.html?frame"})
	if csp := res.Header.Get("Content-Security-Policy"); !slices.Equal(cspDirective(csp, "default-src"), []string{"data:", "blob:", "'unsafe-inline'"}) || slices.Contains(cspDirective(csp, "sandbox"), "allow-scripts") {
		t.Errorf("policy without Sec-Fetch headers: %q", csp)
	}
	if err := chromedp.Do(ctx, chromedp.Navigate(pc.URL+"/page.html?frame")); err != nil {
		t.Fatal(err)
	}
	if at, err := chromedp.Run(ctx, chromedp.Evaluate[string](`location.pathname + location.search`)); err != nil || at != "/page.html" {
		t.Errorf("the page opened outside the viewer ended up at %q %v", at, err)
	}
}

func TestDriveFolderNamedSIsNotShadowed(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	if err := os.MkdirAll(filepath.Join(pc.Root, "s"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pc.Root, "s", "a.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	tok := token(t, pc.URL, apptest.Admin, apptest.Password)
	if res, body := send(t, nil, req{method: "GET", url: pc.URL + "/s/a.txt", bearer: tok}); res.StatusCode != 200 || body != "mine" {
		t.Errorf("file in the drive folder s: %d %q", res.StatusCode, body)
	}
}
