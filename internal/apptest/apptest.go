// Package apptest starts real nodes for end-to-end tests, through the same
// wiring as cmd/syncem.
package apptest

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/app"
	"github.com/Thanhbinh1905/syncem/internal/config"
)

// Admin and Password are the first admin of a control started by Start.
const (
	Admin    = "u"
	Password = "password1"
)

// Node is a running node.
type Node struct {
	URL      string
	Root     string
	StateDir string
	App      *app.App
	Server   *httptest.Server // close it to make the node unreachable while it still reports in
}

// Options change how a node starts.
type Options struct {
	Join    string // join code: start as a member of that cluster
	NoAdmin bool   // leave the control without accounts, to test the setup page
	Name    string
	Legacy  [2]string // SYNCEM_USER and SYNCEM_PASSWORD instead of the default admin
	GitHub  string    // base URL serving both the GitHub API and archive downloads
	Domain  string    // a domain address outsiders could open; no certificate is ever issued
	Now     func() time.Time
	Wrap    func(http.Handler) http.Handler
}

// Start runs a node on a loopback port until the test ends.
func Start(t *testing.T, o Options) *Node {
	t.Helper()
	ts := httptest.NewUnstartedServer(nil)
	n := &Node{URL: "http://" + ts.Listener.Addr().String(), Root: t.TempDir(), StateDir: t.TempDir(), Server: ts}
	cfg := config.Server{
		Addr:           ts.Listener.Addr().String(),
		Root:           n.Root,
		StateDir:       n.StateDir,
		Join:           o.Join,
		Advertise:      []string{n.URL},
		GitHubAPI:      o.GitHub,
		GitHubCodeload: o.GitHub,
	}
	switch {
	case o.Legacy != [2]string{}:
		cfg.User, cfg.Password = o.Legacy[0], o.Legacy[1]
	case !o.NoAdmin && o.Join == "":
		cfg.User, cfg.Password = Admin, Password
	}
	if o.Name != "" || o.Domain != "" {
		if err := writeSettings(filepath.Join(n.StateDir, "access.json"), o.Name, o.Domain); err != nil {
			t.Fatal(err)
		}
	}
	if o.Domain != "" {
		cfg.ACMEDirectory = "http://127.0.0.1:1/directory"
	}
	ctx, cancel := context.WithCancel(context.Background())
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if o.Now == nil {
		o.Now = time.Now
	}
	a, err := app.NewWithClock(ctx, cfg, log, "test", o.Now)
	if errors.Is(err, app.ErrJoined) {
		a, err = app.NewWithClock(ctx, cfg, log, "test", o.Now)
	}
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	n.App = a
	ts.Config.Handler = a.Router
	if o.Wrap != nil {
		ts.Config.Handler = o.Wrap(a.Router)
	}
	ts.Start()
	t.Cleanup(func() {
		ts.Close()
		cancel()
		a.Close()
	})
	if a.Member != nil {
		WaitFor(t, "first policy", func() bool { return a.Member.Policy().Version > 0 })
	}
	return n
}

// JoinCode makes a join code on a control for its own address.
func (n *Node) JoinCode(t *testing.T) string {
	t.Helper()
	code, _, err := n.App.Control.CreateJoinCode([]string{n.URL})
	if err != nil {
		t.Fatal(err)
	}
	return code
}

// WaitFor polls cond for up to five seconds.
func WaitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

// NoRedirect is a client that returns redirects instead of following them.
var NoRedirect = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func writeSettings(path, name, domain string) error {
	s := map[string]string{"name": name}
	if domain != "" {
		s["domain"], s["tls_addr"] = domain, "127.0.0.1:0"
	}
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return writeFile(path, string(b))
}
