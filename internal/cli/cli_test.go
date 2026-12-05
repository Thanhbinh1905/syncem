package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/cli"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/files"
	"github.com/Thanhbinh1905/syncem/internal/server"
	"github.com/Thanhbinh1905/syncem/web"
)

// newApp starts a real server with the same wiring as cmd/syncem and returns a
// CLI that is not logged in yet.
func newApp(t *testing.T) (*cli.App, string) {
	t.Helper()
	dir := t.TempDir()
	root, _ := os.OpenRoot(dir)
	t.Cleanup(func() { root.Close() })
	pages, err := web.NewPages()
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	now := time.Now
	svc := auth.NewService("u", "pw", auth.NewSigner([]byte(strings.Repeat("k", 32)), now), now)
	ts := httptest.NewServer(server.New(log, auth.NewHandler(svc, pages, log, now), files.NewHandler(files.NewService(root), pages, log, "", true), pages))
	t.Cleanup(ts.Close)
	app := &cli.App{
		Version:    "test",
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		HTTP:       &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Stderr:     io.Discard,
	}
	app.Config = config.Client{Server: ts.URL}
	return app, dir
}

func run(app *cli.App, stdin string, args ...string) (string, int) {
	var out bytes.Buffer
	app.Stdin = strings.NewReader(stdin)
	app.Stdout = &out
	code := app.Run(context.Background(), args)
	return out.String(), code
}

func TestCLIFlow(t *testing.T) {
	app, dir := newApp(t)
	if out, code := run(app, "", "ls"); code != cli.ExitAuth {
		t.Fatalf("ls before login: exit %d\n%s", code, out)
	}
	if out, code := run(app, "pw\n", "login", "--user", "u", "--password-stdin"); code != 0 {
		t.Fatalf("login: %d\n%s", code, out)
	}
	saved, _ := config.LoadClient(app.ConfigPath, func(string) string { return "" })
	if saved.Token == "" {
		t.Fatal("token not saved")
	}

	local := filepath.Join(t.TempDir(), "a.txt")
	if err := os.WriteFile(local, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(app, "", "push", local, "--to", "in")
	out, _ := run(app, "", "push", local, "--to", "in")
	if !strings.Contains(out, "in/a (1).txt") {
		t.Errorf("second push not renamed:\n%s", out)
	}
	out, _ = run(app, "", "ls", "in")
	if !strings.Contains(out, "entries[2]{name,size,modified}:") {
		t.Errorf("ls:\n%s", out)
	}
	if out, code := run(app, "", "ls", "missing"); code != cli.ExitNotFound || !strings.Contains(out, "help[1]:") {
		t.Errorf("ls missing: %d\n%s", code, out)
	}
	if out, _ := run(app, "", "pull", "in/a.txt", "-o", "-"); out != "hello" {
		t.Errorf("pull to stdout = %q", out)
	}
	if _, code := run(app, "", "rm", "in", "nothing"); code != 0 {
		t.Errorf("rm with a missing path should succeed, got %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "in")); !os.IsNotExist(err) {
		t.Error("rm left the folder")
	}
}

func TestAxi(t *testing.T) {
	app, _ := newApp(t)
	run(app, "pw\n", "login", "--user", "u", "--password-stdin")

	call := func(req string) map[string]any {
		out, code := run(app, req, "axi")
		var env map[string]any
		if err := json.Unmarshal([]byte(out), &env); err != nil {
			t.Fatalf("%s: not JSON: %s", req, out)
		}
		if env["outcome"] != "error" && code != 0 {
			t.Errorf("%s: exit %d for outcome %v", req, code, env["outcome"])
		}
		return env
	}
	cases := []struct{ req, outcome, code string }{
		{`{"version":1,"op":"push","path":"n/hi.md","text":"xin chào"}`, "ok", ""},
		{`{"version":1,"op":"push","path":"n/hi.md","text":"x","if_exists":"fail"}`, "refused", "exists"},
		{`{"version":1,"op":"pull","path":"n/nope","inline":true}`, "refused", "not_found"},
		{`{"version":1,"op":"ls","paht":"n"}`, "refused", "bad_request"},
		{`{"version":9,"op":"ls"}`, "refused", "bad_request"},
		{`{"version":1,"op":"mkdir","path":"n"}`, "ok", ""},
	}
	for _, c := range cases {
		env := call(c.req)
		if env["outcome"] != c.outcome || (c.code != "" && env["code"] != c.code) || env["version"] != 1.0 {
			t.Errorf("%s => %v", c.req, env)
		}
	}
	env := call(`{"version":1,"op":"pull","path":"n/hi.md","inline":true}`)
	if env["text"] != "xin chào" {
		t.Errorf("inline pull = %v", env)
	}
	if env := call(`{"version":1,"op":"mkdir","path":"n"}`); env["state"] != "exists" {
		t.Errorf("mkdir twice = %v", env)
	}
}
