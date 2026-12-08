package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/cli"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
)

// newApp starts a real node with the same wiring as cmd/syncem and returns a
// CLI that is not logged in yet.
func newApp(t *testing.T) (*cli.App, string) {
	t.Helper()
	n := apptest.Start(t, apptest.Options{})
	return newCLI(t, n.URL), n.Root
}

func newCLI(t *testing.T, server string) *cli.App {
	app := &cli.App{
		Version:    "test",
		ConfigPath: filepath.Join(t.TempDir(), "config.json"),
		HTTP:       &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Stderr:     io.Discard,
	}
	app.Config = config.Client{Server: server}
	return app
}

func run(app *cli.App, stdin string, args ...string) (string, int) {
	var out bytes.Buffer
	app.Stdin = strings.NewReader(stdin)
	app.Stdout = &out
	code := app.Run(context.Background(), args)
	return out.String(), code
}

func TestLogoutRevokesScopedToken(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	uid := n.App.Control.Users()[0].ID
	secret, _, err := n.App.Control.NewSession(uid, policy.KindAPI, "test", 0, []policy.Grant{{NodeID: n.App.NodeID, Path: "/", Access: policy.Read}}, "")
	if err != nil {
		t.Fatal(err)
	}
	app := newCLI(t, n.URL)
	if out, code := run(app, secret, "login", n.URL+"/__syncem/connect", "--with-token"); code != cli.ExitOK {
		t.Fatalf("login with token: %d %s", code, out)
	}
	if out, code := run(app, "", "logout"); code != cli.ExitOK {
		t.Fatalf("logout: %d %s", code, out)
	}
	if app.Config.Token != "" {
		t.Fatal("logout kept credentials")
	}
	app.Config.Token = secret
	if out, code := run(app, "", "ls"); code != cli.ExitAuth {
		t.Fatalf("revoked token still usable: %d %s", code, out)
	}
}

func TestCLIFlow(t *testing.T) {
	app, dir := newApp(t)
	if out, code := run(app, "", "ls"); code != cli.ExitAuth {
		t.Fatalf("ls before login: exit %d\n%s", code, out)
	}
	if out, code := run(app, apptest.Password+"\n", "login", "--user", apptest.Admin, "--password-stdin"); code != 0 {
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

func TestCLIUsesMultiScopeTokenAcrossNodes(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	laptop := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t), Name: "Laptop"})
	if err := os.Mkdir(filepath.Join(pc.Root, "Archive"), 0o755); err != nil {
		t.Fatal(err)
	}
	u, err := pc.App.Control.Login(apptest.Admin, apptest.Password)
	if err != nil {
		t.Fatal(err)
	}
	secret, sess, err := pc.App.Control.NewSession(u.ID, policy.KindAPI, "cli test", 0, []policy.Grant{
		{NodeID: pc.App.NodeID, Path: "Archive", Access: policy.Read},
		{NodeID: laptop.App.NodeID, Path: "Drop", Access: policy.Write},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	apptest.WaitFor(t, "scopes replicated and Laptop address advertised", func() bool {
		_, ok := laptop.App.Member.Policy().Session(sess.ID)
		n, found := pc.App.Control.Policy().Node(laptop.App.NodeID)
		return ok && found && len(n.Addrs) > 0
	})
	app := newCLI(t, pc.URL)
	app.Config.Token = secret
	if out, code := run(app, "", "--json"); code != 0 || !strings.Contains(out, `"scopes"`) || !strings.Contains(out, `"path":"Archive"`) || !strings.Contains(out, `"path":"Drop"`) {
		t.Errorf("CLI status did not report both scopes: %d %s", code, out)
	}
	if out, code := run(app, "", "ls", "PC:/Archive"); code != 0 {
		t.Errorf("read archive: %d %s", code, out)
	}
	if out, code := run(app, "not allowed", "push", "-", "--to", "PC:/Archive", "--name", "report.txt"); code == 0 {
		t.Errorf("wrote with read-only scope: %s", out)
	}
	if out, code := run(app, "from the CLI", "push", "-", "--to", "Laptop:/Drop", "--name", "report.txt"); code != 0 {
		t.Fatalf("upload to new folder on Laptop: %d %s", code, out)
	}
	if out, code := run(app, "", "pull", "Laptop:/Drop/report.txt", "-o", "-"); code != 0 || out != "from the CLI" {
		t.Errorf("read back from Laptop: %d %s", code, out)
	}
}

func TestLoginReplacesOnlySavedToken(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	first, second := newCLI(t, n.URL), newCLI(t, n.URL)
	login := func(app *cli.App, args ...string) {
		t.Helper()
		args = append([]string{"login", "--user", apptest.Admin, "--password-stdin"}, args...)
		if out, code := run(app, apptest.Password+"\n", args...); code != 0 {
			t.Fatalf("login: %d\n%s", code, out)
		}
	}
	login(first)
	old := first.Config
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range n.App.Control.Sessions(n.App.Control.Policy().Users[0].ID) {
		if s.Name != "CLI · "+host {
			t.Fatalf("default token name = %q", s.Name)
		}
	}
	login(second)
	stale := newCLI(t, n.URL)
	stale.Config = old
	if out, code := run(stale, "", "ls"); code != 0 {
		t.Fatalf("login to a separate config revoked the first token: exit %d\n%s", code, out)
	}
	login(first, "--name", "test replacement")
	found := false
	for _, s := range n.App.Control.Sessions(n.App.Control.Policy().Users[0].ID) {
		found = found || s.Name == "test replacement"
	}
	if !found {
		t.Fatal("custom token name was not used")
	}
	if out, code := run(stale, "", "ls"); code != cli.ExitAuth {
		t.Fatalf("replaced token still works: exit %d\n%s", code, out)
	}
	for _, app := range []*cli.App{first, second} {
		if out, code := run(app, "", "ls"); code != 0 {
			t.Fatalf("valid token stopped working: exit %d\n%s", code, out)
		}
	}
}

func TestAxi(t *testing.T) {
	app, _ := newApp(t)
	run(app, apptest.Password+"\n", "login", "--user", apptest.Admin, "--password-stdin")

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

func TestMachinePrefix(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	laptop := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t), Name: "Laptop"})
	apptest.WaitFor(t, "laptop address", func() bool {
		n, ok := pc.App.Control.Policy().Node(laptop.App.NodeID)
		return ok && len(n.Addrs) > 0
	})

	// Logging in through the laptop goes to the control; the token works everywhere.
	app := newCLI(t, laptop.URL)
	if out, code := run(app, apptest.Password+"\n", "login", "--user", apptest.Admin, "--password-stdin"); code != 0 {
		t.Fatalf("login via member: %d %s", code, out)
	}
	app = newCLI(t, pc.URL)
	app.Config.Token = loginToken(t, pc.URL)
	apptest.WaitFor(t, "token on the laptop", func() bool {
		_, code := run(app, "", "ls", "laptop:/")
		return code == 0
	})
	if out, code := run(app, "hello", "push", "-", "--name", "a.txt", "--to", "Laptop:/Drop"); code != 0 {
		t.Fatalf("push to laptop: %d %s", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(laptop.Root, "Drop", "a.txt")); string(b) != "hello" {
		t.Fatalf("file on the laptop = %q", b)
	}
	if _, err := os.Stat(filepath.Join(pc.Root, "Drop")); err == nil {
		t.Fatal("the push landed on the PC")
	}
	out, code := run(app, "", "--node", "laptop", "ls", "Drop")
	if code != 0 || !strings.Contains(out, "a.txt") {
		t.Fatalf("--node ls: %d %s", code, out)
	}
	if out, code := run(app, "", "mv", "laptop:/Drop/b.txt", "pc:/b.txt"); code != 2 {
		t.Fatalf("paths on two machines: %d %s", code, out)
	}
	if out, code := run(app, "", "ls", "nowhere:/"); code == 0 || !strings.Contains(out, "no machine") {
		t.Fatalf("unknown machine: %d %s", code, out)
	}
	out, code = run(app, "", "nodes", "--json")
	if code != 0 || !strings.Contains(out, laptop.URL) || !strings.Contains(out, `"self":true`) {
		t.Fatalf("nodes: %d %s", code, out)
	}
	out, code = run(app, `{"version":1,"op":"pull","path":"laptop:/Drop/a.txt","inline":true}`, "axi")
	if code != 0 || !strings.Contains(out, `"text":"hello"`) {
		t.Fatalf("axi pull from laptop: %d %s", code, out)
	}
}

func TestNodesNoReachableAddress(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	laptop := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t), Name: "Laptop"})
	apptest.WaitFor(t, "laptop address", func() bool {
		n, ok := pc.App.Control.Policy().Node(laptop.App.NodeID)
		return ok && len(n.Addrs) > 0
	})
	app := newCLI(t, pc.URL)
	app.Config.Token = loginToken(t, pc.URL)
	laptop.Server.Close()
	if !pc.App.Control.Online(laptop.App.NodeID) {
		t.Fatal("the laptop should still count as online")
	}
	out, code := run(app, "", "nodes")
	if code != 0 || !strings.Contains(out, `Laptop,`) || !strings.Contains(out, "no reachable address") || strings.Contains(out, "offline") {
		t.Fatalf("nodes: %d %s", code, out)
	}
	out, code = run(app, "", "nodes", "--json")
	if code != 0 || !strings.Contains(out, `"online":true`) {
		t.Fatalf("nodes --json: %d %s", code, out)
	}
}

func loginToken(t *testing.T, server string) string {
	t.Helper()
	app := newCLI(t, server)
	if out, code := run(app, apptest.Password+"\n", "login", "--user", apptest.Admin, "--password-stdin"); code != 0 {
		t.Fatalf("login: %d %s", code, out)
	}
	return app.Config.Token
}

func TestRefusedByPermissions(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	ctrl := n.App.Control
	self := ctrl.SelfNode()
	tok, _, err := ctrl.CreateInvite(control.InviteSpec{Name: "guest", Role: policy.RoleMember, Grants: []policy.Grant{
		{NodeID: self, Path: "Shared", Access: policy.Read},
		{NodeID: self, Path: "Small", Access: policy.Write, Quota: 4},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.AcceptInvite(tok, "guestpass1"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(n.Root, "Shared"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(n.Root, "Small"), 0o755); err != nil {
		t.Fatal(err)
	}
	app := newCLI(t, n.URL)
	if out, code := run(app, "guestpass1\n", "login", "--user", "guest", "--password-stdin"); code != 0 {
		t.Fatalf("login: %d %s", code, out)
	}
	for _, c := range []struct{ req, code string }{
		{`{"version":1,"op":"push","path":"Shared/a.txt","text":"no"}`, "forbidden"},
		{`{"version":1,"op":"push","path":"Small/a.txt","text":"too big"}`, "quota"},
	} {
		out, _ := run(app, c.req, "axi")
		if !strings.Contains(out, `"outcome":"refused"`) || !strings.Contains(out, `"code":"`+c.code+`"`) {
			t.Errorf("%s: %s", c.req, out)
		}
	}
}
