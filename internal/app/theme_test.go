package app_test

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/cli"
	"github.com/Thanhbinh1905/syncem/internal/client"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/control"
)

var stylesheetLink = regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)" id="theme-css">`)

// cspDirective returns the sources of one directive of a policy.
func cspDirective(policy, name string) []string {
	for d := range strings.SplitSeq(policy, ";") {
		f := strings.Fields(d)
		if len(f) > 0 && f[0] == name {
			return f[1:]
		}
	}
	return nil
}

func TestPagesConfineThemesToThisOrigin(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	c := browser(t)
	if res, err := c.PostForm(n.URL+"/login", map[string][]string{"user": {apptest.Admin}, "password": {apptest.Password}}); err != nil || res.StatusCode != 303 {
		t.Fatalf("login: %v", err)
	}
	for _, page := range []string{"/login", "/", "/__syncem/manage", "/__syncem/handoff"} {
		client := c
		if page == "/login" {
			client = nil
		}
		res, body := send(t, client, req{method: "GET", url: n.URL + page, hdr: map[string]string{"Accept": "text/html"}})
		if res.StatusCode != 200 {
			t.Fatalf("%s: %d", page, res.StatusCode)
		}
		csp := res.Header.Get("Content-Security-Policy")
		for name, want := range map[string]string{"style-src": "'self'", "font-src": "'self'", "script-src": "'self'", "object-src": "'none'", "base-uri": "'none'", "frame-ancestors": "'none'"} {
			if got := strings.Join(cspDirective(csp, name), " "); got != want {
				t.Errorf("%s: %s = %q, want %q (policy %q)", page, name, got, want, csp)
			}
		}
		if got := strings.Join(cspDirective(csp, "img-src"), " "); got != "'self' data:" {
			t.Errorf("%s: img-src = %q", page, got)
		}
		m := stylesheetLink.FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("%s links no theme stylesheet", page)
		}
		res, css := send(t, nil, req{method: "GET", url: n.URL + m[1]})
		if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/css") || !strings.Contains(css, "Patrick Hand") {
			t.Errorf("%s: theme stylesheet %s: %d %q", page, m[1], res.StatusCode, res.Header.Get("Content-Type"))
		}
	}
}

func TestThemeGuideLinks(t *testing.T) {
	if _, err := exec.LookPath("google-chrome"); err != nil && os.Getenv("CI") == "" {
		t.Skip("no google-chrome")
	}
	n := apptest.Start(t, apptest.Options{})
	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(),
		append(chromedp.DefaultExecAllocatorOptions[:], chromedp.NoSandbox, chromedp.UserDataDir(t.TempDir()))...)
	defer cancelAlloc()
	ctx, cancel := chromedp.NewContext(alloc)
	defer cancel()
	ctx, timeout := context.WithTimeout(ctx, 30*time.Second)
	defer timeout()

	account := n.URL + "/__syncem/manage"
	if err := chromedp.Do(ctx, chromedp.Navigate(n.URL+"/login?next=/__syncem/manage"),
		chromedp.SetValue(chromedp.CSS(`input[name=user]`), apptest.Admin),
		chromedp.SetValue(chromedp.CSS(`input[name=password]`), apptest.Password),
		chromedp.Click(chromedp.CSS(`form button[type=submit]`)),
		chromedp.WaitVisible(chromedp.CSS(`[data-install]`))); err != nil {
		t.Fatal(err)
	}

	const guide = "https://github.com/Thanhbinh1905/syncem/blob/main/themes/template/README.md"
	for _, lang := range []struct{ code, label string }{{"en", "Create your own theme"}, {"vi", "Tự tạo giao diện"}} {
		t.Run(lang.code, func(t *testing.T) {
			if _, err := chromedp.Run(ctx, chromedp.Evaluate[string](fmt.Sprintf(`document.cookie = %q`, "syncem_lang="+lang.code+"; Path=/"))); err != nil {
				t.Fatal(err)
			}
			if err := chromedp.Do(ctx, chromedp.Navigate(account),
				chromedp.WaitVisible(chromedp.CSS(`html[lang="`+lang.code+`"] [data-install]`))); err != nil {
				t.Fatal(err)
			}
			check := func(region string) {
				got, err := chromedp.Run(ctx, chromedp.Evaluate[string](fmt.Sprintf(`(() => {
					const link = document.querySelector(%q);
					return link?.getClientRects().length ? link.textContent.trim() : "";
				})()`, region+` a[href="`+guide+`"][target="_blank"][rel~="noopener"][rel~="noreferrer"]`)))
				if err != nil || got != lang.label {
					t.Errorf("%s: visible guide link text = %q, want %q (error: %v)", region, got, lang.label, err)
				}
			}
			check(`[data-fold=acc-theme]`)
			if _, err := chromedp.Run(ctx, chromedp.Evaluate[bool](`document.querySelector('[data-install]').click(); true`)); err != nil {
				t.Fatal(err)
			}
			check(`.sheet`)
		})
	}
}

// fakeGitHub serves repositories whose default branch holds the given files.
func fakeGitHub(t *testing.T, repos map[string]map[string]string) string {
	t.Helper()
	const sha = "0123456789abcdef0123456789abcdef01234567"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/{owner}/{repo}", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("owner") + "/" + r.PathValue("repo")
		if repos[name] == nil {
			http.NotFound(w, r)
			return
		}
		fmt.Fprintf(w, `{"full_name": %q, "description": "test theme", "html_url": "https://github.com/%s", "stargazers_count": 7, "default_branch": "main", "owner": {"login": %q}}`, name, name, r.PathValue("owner"))
	})
	mux.HandleFunc("GET /repos/{owner}/{repo}/releases/latest", http.NotFound)
	mux.HandleFunc("GET /repos/{owner}/{repo}/commits/{ref}", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, sha) })
	mux.HandleFunc("GET /{owner}/{repo}/tar.gz/{sha}", func(w http.ResponseWriter, r *http.Request) {
		files := repos[r.PathValue("owner")+"/"+r.PathValue("repo")]
		gz := gzip.NewWriter(w)
		tw := tar.NewWriter(gz)
		for name, body := range files {
			if err := tw.WriteHeader(&tar.Header{Name: r.PathValue("repo") + "-" + sha + "/" + name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
				t.Error(err)
			}
			if _, err := io.WriteString(tw, body); err != nil {
				t.Error(err)
			}
		}
		if err := errors.Join(tw.Close(), gz.Close()); err != nil {
			t.Error(err)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}

func sampleTheme(css string) map[string]string {
	return map[string]string{
		"theme.json":  `{"schema": 1, "name": "Paper", "author": "octo", "theme_color": "#123456"}`,
		"theme.css":   css,
		"preview.png": "\x89PNG\r\n\x1a\n0000",
		"README.md":   "# Paper",
	}
}

func withFile(files map[string]string, name, body string) map[string]string {
	files[name] = body
	return files
}

func TestCLITheme(t *testing.T) {
	gh := fakeGitHub(t, map[string]map[string]string{"octo/paper": sampleTheme("body{}")})
	pc := apptest.Start(t, apptest.Options{GitHub: gh})
	member := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t)})
	hc := http.DefaultClient
	c, err := client.New(member.URL, "", hc)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := c.Login(t.Context(), apptest.Admin, apptest.Password)
	if err != nil {
		t.Fatal(err)
	}
	a := cli.App{Config: config.Client{Server: member.URL, Token: tok}, HTTP: hc, Stderr: io.Discard}
	run := func(parts ...string) string {
		t.Helper()
		var out strings.Builder
		a.Stdout = &out
		if code := a.Run(t.Context(), append(parts, "--json")); code != 0 {
			t.Fatalf("syncem %s: exit %d: %s", strings.Join(parts, " "), code, out.String())
		}
		return out.String()
	}
	if got := run("theme", "install", "octo/paper"); !strings.Contains(got, `"id":"octo/paper"`) {
		t.Fatalf("install: %s", got)
	}
	run("theme", "use", "octo/paper")
	if got := run("theme", "list"); !strings.Contains(got, `"current":"octo/paper"`) {
		t.Fatalf("use/list: %s", got)
	}
	run("theme", "remove", "octo/paper")
	if got := run("theme", "list"); strings.Contains(got, "octo/paper") || !strings.Contains(got, `"current":"notebook"`) {
		t.Fatalf("remove: %s", got)
	}
}

func TestCLIThemeBeforePolicyCatchUp(t *testing.T) {
	gh := fakeGitHub(t, map[string]map[string]string{"octo/paper": sampleTheme("body{}")})
	var offline atomic.Bool
	pc := apptest.Start(t, apptest.Options{GitHub: gh, Wrap: func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/cluster/policy" {
				switch r.URL.Query().Get("v") {
				case "0":
				case "":
					if offline.Load() {
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
				default:
					<-r.Context().Done()
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}})
	member := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t)})
	var out strings.Builder
	a := cli.App{
		ConfigPath: t.TempDir() + "/config.json",
		Stdin:      strings.NewReader(apptest.Password + "\n"), Stdout: &out, Stderr: io.Discard,
	}
	if code := a.Run(t.Context(), []string{"login", member.URL, "--user", apptest.Admin, "--password-stdin", "--json"}); code != 0 {
		t.Fatalf("syncem login: exit %d: %s", code, out.String())
	}
	a.Config.ServerOverride = member.URL
	out.Reset()
	if code := a.Run(t.Context(), []string{"theme", "install", "octo/paper", "--json"}); code != 0 || !strings.Contains(out.String(), `"id":"octo/paper"`) {
		t.Fatalf("syncem theme install octo/paper: exit %d: %s", code, out.String())
	}

	request := req{method: "GET", url: member.URL + "/api/nodes", bearer: a.Config.Token}
	offline.Store(true)
	if res, _ := send(t, nil, request); res.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("fresh token without current policy: got %d, want 503", res.StatusCode)
	}
	offline.Store(false)
	if res, _ := send(t, nil, req{method: "DELETE", url: pc.URL + "/api/token", bearer: a.Config.Token, hdr: api}); res.StatusCode != http.StatusNoContent {
		t.Fatalf("revoke token: got %d, want 204", res.StatusCode)
	}
	if res, _ := send(t, nil, request); res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token with delayed policy: got %d, want 401", res.StatusCode)
	}
}

func TestThemeInstallChooseAndSync(t *testing.T) {
	gh := fakeGitHub(t, map[string]map[string]string{
		"octo/paper":    sampleTheme(`body { color: #123456; }`),
		"octo/script":   func() map[string]string { f := sampleTheme(`body{}`); f["build.js"] = "alert(1)"; return f }(),
		"octo/external": sampleTheme(`body { background: url(https://evil.example/x.png) }`),
		"octo/import":   sampleTheme(`@import url(theme.css);`),
		"octo/svg-metadata": withFile(sampleTheme(`body{}`), "icons/x.svg",
			`<svg xmlns="http://www.w3.org/2000/svg"><metadata><foreignObject><iframe xmlns="http://www.w3.org/1999/xhtml" src="https://evil.example/"/></foreignObject></metadata></svg>`),
		"octo/svg-fill": withFile(sampleTheme(`body{}`), "icons/x.svg",
			`<svg xmlns="http://www.w3.org/2000/svg"><rect width="4" height="4" fill="url(https://evil.example/paint.svg#x)"/></svg>`),
		"octo/nested": func() map[string]string {
			f := map[string]string{"README.md": "# Paper"}
			for p, b := range sampleTheme(`body{}`) {
				f["paper/"+p] = b
			}
			return f
		}(),
	})
	pc := apptest.Start(t, apptest.Options{Name: "PC", GitHub: gh})
	laptop := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t), Name: "Laptop"})
	c := browser(t)
	if res, err := c.PostForm(pc.URL+"/login", url.Values{"user": {apptest.Admin}, "password": {apptest.Password}}); err != nil || res.StatusCode != 303 {
		t.Fatalf("login: %v", err)
	}

	var list struct {
		Themes     []struct{ ID, Name, CSS, Preview string }
		Current    string
		CanInstall bool `json:"can_install"`
	}
	_, body := send(t, c, req{method: "GET", url: pc.URL + "/api/themes"})
	if err := json.Unmarshal([]byte(body), &list); err != nil || list.Current != "notebook" || !list.CanInstall {
		t.Fatalf("themes: %v %s", err, body)
	}

	// Themes that break the rules are refused before anything is stored.
	for repo, code := range map[string]string{"octo/script": "script", "octo/external": "css-external-url", "octo/import": "css-import", "octo/svg-metadata": "svg", "octo/svg-fill": "svg"} {
		res, body := send(t, c, req{method: "POST", url: pc.URL + "/api/admin/themes/inspect", body: `{"repo": "` + repo + `"}`, hdr: api})
		if res.StatusCode != 422 || !strings.Contains(body, code) {
			t.Errorf("inspect %s: %d %s", repo, res.StatusCode, body)
		}
	}
	// A theme kept in one folder of its repository is found there.
	if res, body := send(t, c, req{method: "POST", url: pc.URL + "/api/admin/themes/inspect", body: `{"repo": "octo/nested"}`, hdr: api}); res.StatusCode != 200 || !strings.Contains(body, `"name":"Paper"`) {
		t.Errorf("inspect a theme in a folder: %d %s", res.StatusCode, body)
	}
	if res, _ := send(t, c, req{method: "POST", url: pc.URL + "/api/admin/themes/inspect", body: `{"repo": "octo/missing"}`, hdr: api}); res.StatusCode != 404 {
		t.Errorf("inspect a missing repo: %d", res.StatusCode)
	}

	// Inspect shows the repository and the preview, then install stores the theme.
	var cand struct {
		ID, Name, Commit, Hash string
		Preview                string              `json:"preview_image"`
		RepoInfo               struct{ Stars int } `json:"repo_info"`
	}
	res, body := send(t, c, req{method: "POST", url: pc.URL + "/api/admin/themes/inspect", body: `{"repo": "https://github.com/octo/paper"}`, hdr: api})
	if err := json.Unmarshal([]byte(body), &cand); res.StatusCode != 200 || err != nil || cand.ID != "octo/paper" || cand.RepoInfo.Stars != 7 || !strings.HasPrefix(cand.Preview, "data:image/png;base64,") {
		t.Fatalf("inspect: %d %s", res.StatusCode, body)
	}
	if res, body := send(t, c, req{method: "POST", url: pc.URL + "/api/admin/themes", body: `{"repo": "octo/paper", "commit": "` + cand.Commit + `"}`, hdr: api}); res.StatusCode != 200 {
		t.Fatalf("install: %d %s", res.StatusCode, body)
	}

	// The admin picks it: the cookie follows and every page wears it.
	res, body = send(t, c, req{method: "PUT", url: pc.URL + "/api/me/theme", body: `{"theme": "octo/paper"}`, hdr: api})
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Set-Cookie"), "syncem_theme=octo/paper") {
		t.Fatalf("choose: %d %s %q", res.StatusCode, body, res.Header.Get("Set-Cookie"))
	}
	css := "/__syncem/themes/" + cand.Hash + "/theme.css"
	_, page := send(t, c, req{method: "GET", url: pc.URL + "/", hdr: map[string]string{"Accept": "text/html"}})
	if m := stylesheetLink.FindStringSubmatch(page); m == nil || m[1] != css || !strings.Contains(page, `content="#123456"`) {
		t.Fatalf("files page does not wear the theme: %v", m)
	}
	if res, _ := send(t, c, req{method: "PUT", url: pc.URL + "/api/me/theme", body: `{"theme": "octo/nothing"}`, hdr: api}); res.StatusCode != 400 {
		t.Errorf("unknown theme: %d", res.StatusCode)
	}

	// The member fetches the theme from the control and serves it too.
	apptest.WaitFor(t, "the theme on the laptop", func() bool {
		res, _ := send(t, nil, req{method: "GET", url: laptop.URL + css})
		return res.StatusCode == 200
	})
	for _, u := range laptop.App.Member.Policy().Users {
		if u.Name == apptest.Admin && u.Theme != "octo/paper" {
			t.Errorf("laptop policy theme = %q", u.Theme)
		}
	}

	// Members cannot install.
	tok, _, _ := pc.App.Control.CreateInvite(control.InviteSpec{Name: "lan"})
	if _, err := pc.App.Control.AcceptInvite(tok, "password9"); err != nil {
		t.Fatal(err)
	}
	lan := browser(t)
	if res, err := lan.PostForm(pc.URL+"/login", url.Values{"user": {"lan"}, "password": {"password9"}}); err != nil || res.StatusCode != 303 {
		t.Fatalf("member login: %v", err)
	}
	if res, _ := send(t, lan, req{method: "POST", url: pc.URL + "/api/admin/themes", body: `{"repo": "octo/paper", "commit": "` + cand.Commit + `"}`, hdr: api}); res.StatusCode != 403 {
		t.Errorf("member install: %d", res.StatusCode)
	}

	// Removing the theme takes it off every node and its users back to Notebook.
	if res, body := send(t, c, req{method: "DELETE", url: pc.URL + "/api/admin/themes/octo/paper", hdr: api}); res.StatusCode != 204 {
		t.Fatalf("remove: %d %s", res.StatusCode, body)
	}
	_, body = send(t, c, req{method: "GET", url: pc.URL + "/api/themes"})
	if !strings.Contains(body, `"current":"notebook"`) || strings.Contains(body, "octo/paper") {
		t.Errorf("after removal: %s", body)
	}
	apptest.WaitFor(t, "the theme gone from the laptop", func() bool {
		res, _ := send(t, nil, req{method: "GET", url: laptop.URL + css})
		return res.StatusCode == 404
	})
}
