package app_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
)

var stylesheetLink = regexp.MustCompile(`<link rel="stylesheet" href="([^"]+)" id="theme-css">`)

// cspDirective returns the sources of one directive of a policy.
func cspDirective(policy, name string) []string {
	for _, d := range strings.SplitSeq(policy, ";") {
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
