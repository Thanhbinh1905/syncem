package setup

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/client"
	"github.com/Thanhbinh1905/syncem/internal/cluster"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/health"
)

func TestSetupCLI(t *testing.T) {
	var output bytes.Buffer
	called := false
	r := Runner{
		Input: strings.NewReader("3\nhttps://control.example/__syncem/connect\n"), Output: &output, Terminal: true,
		Login: func(_ context.Context, login Login) error {
			called = true
			if login.Server != "https://control.example/__syncem/connect" || login.User != "" || !login.Plain {
				t.Fatalf("unexpected login: %+v", login)
			}
			return nil
		},
	}
	if err := r.Run(t.Context(), []string{"--plain"}); err != nil {
		t.Fatal(err)
	}
	if !called || !strings.Contains(output.String(), "What is this machine for?") || strings.Contains(output.String(), "\x1b") {
		t.Fatalf("login called=%v; output=%q", called, &output)
	}
}

func TestSetupHost(t *testing.T) {
	var output bytes.Buffer
	home := t.TempDir()
	node := apptest.Start(t, apptest.Options{NoAdmin: true})
	writeTestEnv(t, home, "SYNCEM_STATE_DIR="+node.StateDir+"\nSYNCEM_ADDR="+strings.TrimPrefix(node.URL, "http://")+"\n")
	password := filepath.Join(home, "password")
	if err := os.WriteFile(password, []byte("test-password\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	started, loggedIn := 0, 0
	r := Runner{
		Home: home, Input: strings.NewReader("1\n1\n\nadmin\ny\n"), Output: &output, Terminal: true,
		start: func(_ context.Context, s service) error {
			started++
			if !node.App.Control.NeedsSetup() || s.root() != filepath.Join(home, "syncem") || !strings.Contains(output.String(), "Review") {
				t.Fatalf("service started before review, or with wrong folder: %s", &output)
			}
			return nil
		},
		Login: func(ctx context.Context, login Login) error {
			loggedIn++
			c, err := client.New(login.Server, "", nil)
			if err != nil {
				return err
			}
			_, err = c.LoginNamed(ctx, login.User, login.Password, "setup test")
			return err
		},
	}
	if err := r.Run(t.Context(), []string{"--plain", "--admin-password-file", password}); err != nil {
		t.Fatal(err)
	}
	if started != 1 || loggedIn != 1 || !strings.Contains(output.String(), "Signed in the CLI as admin.\nOpen syncem: ") ||
		!strings.Contains(output.String(), "syncem admin join-code create") || strings.Contains(output.String(), "test-password") {
		t.Fatalf("unexpected setup outcome: %s", &output)
	}
	if err := r.Run(t.Context(), []string{"--role", "host", "--service", "user", "--non-interactive"}); err != nil {
		t.Fatal(err)
	}
	if started != 1 || loggedIn != 1 {
		t.Fatalf("rerun replaced the existing admin: %s", &output)
	}
}

func TestSetupJoin(t *testing.T) {
	var output bytes.Buffer
	home := t.TempDir()
	controlNode := apptest.Start(t, apptest.Options{})
	code := controlNode.JoinCode(t)
	link := controlNode.URL + control.JoinPath + "#" + code
	loopback := httptest.NewUnstartedServer(nil)
	writeTestEnv(t, home, "SYNCEM_ADDR="+loopback.Listener.Addr().String()+"\n")
	started := 0
	r := Runner{
		Home: home, Hostname: "laptop", Input: strings.NewReader("2\n1\nMy-Node\n\ny\n"), Output: &output, Terminal: true,
		start: func(_ context.Context, s service) error {
			started++
			if s.env.get("SYNCEM_JOIN") != code || s.env.get("SYNCEM_NAME") != "My-Node" || !strings.Contains(output.String(), controlNode.URL) {
				t.Fatalf("unexpected join plan: %s", &output)
			}
			if err := control.WriteFileAtomic(s.env.path, []byte(strings.Join(s.env.lines, "\n")+"\n")); err != nil {
				return err
			}
			member := apptest.Start(t, apptest.Options{Join: code, Name: "My-Node"})
			id, err := cluster.LoadIdentity(filepath.Join(member.StateDir, "node.json"))
			if err != nil {
				return err
			}
			if err := cluster.SaveIdentity(filepath.Join(s.stateDir, "node.json"), id); err != nil {
				return err
			}
			if err := cluster.SaveSettings(filepath.Join(s.stateDir, "access.json"), cluster.Settings{RelayNote: "Point A or CNAME for new.example to relay.example"}); err != nil {
				return err
			}
			loopback.Config.Handler = http.HandlerFunc(member.App.Router.ServeHTTP)
			loopback.Start()
			t.Cleanup(loopback.Close)
			return nil
		},
	}
	joinFile := filepath.Join(home, "join-link")
	if err := os.WriteFile(joinFile, []byte(link+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := r.Run(t.Context(), []string{"--plain", "--join-file", joinFile}); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"Membership: joined cluster", "Reachability:", "new.example to relay.example"} {
		if !strings.Contains(output.String(), line) {
			t.Fatalf("missing %q in %s", line, &output)
		}
	}
	b, err := os.ReadFile(filepath.Join(home, ".config", "syncem", "server.env"))
	if err != nil || strings.Contains(string(b), "SYNCEM_JOIN=") || strings.Contains(output.String(), code) {
		t.Fatal("join code leaked or was not cleared", err)
	}
	if err := r.Run(t.Context(), []string{"--role", "join", "--service", "user", "--join", "invalid", "--non-interactive"}); err != nil {
		t.Fatal(err)
	}
	if started != 1 {
		t.Fatalf("rerun attempted to join: %s", &output)
	}
}

func TestSetupRerun(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("systemd requires Linux")
	}
	t.Cleanup(health.StartLocal("v2.5.1", slog.Default()))
	for _, role := range []string{"Host", "Member"} {
		t.Run(role, func(t *testing.T) {
			home := t.TempDir()
			state := t.TempDir()
			if role == "Member" {
				if err := cluster.SaveIdentity(filepath.Join(state, "node.json"), cluster.Identity{Role: cluster.RoleMember}); err != nil {
					t.Fatal(err)
				}
			}
			writeTestEnv(t, home, "SYNCEM_STATE_DIR="+state+"\nSYNCEM_ADDR=:8460\n")
			conf := filepath.Join(home, ".config", "syncem")
			if err := os.Chmod(conf, 0o775); err != nil {
				t.Fatal(err)
			}
			unit := filepath.Join(home, ".config", "systemd", "user", "syncem.service")
			if err := control.WriteFileAtomic(unit, []byte("[Service]\n")); err != nil {
				t.Fatal(err)
			}
			bin := t.TempDir()
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			calls := filepath.Join(bin, "calls")
			t.Setenv("CALLS", calls)
			manager := fmt.Sprintf(`#!/bin/sh
printf '%%s\n' "$*" >> "$CALLS"
case "$*" in
  *' show '*) printf 'ActiveState=active\nMainPID=%%s\n' %d ;;
esac
`, os.Getpid())
			if err := os.WriteFile(filepath.Join(bin, "systemctl"), []byte(manager), 0o700); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			input := strings.NewReader("unread\n")
			r := Runner{Home: home, Input: input, Output: &output, Terminal: true, Version: "v2.5.1"}
			if err := r.Run(t.Context(), []string{"--service", "system", "--non-interactive"}); err == nil || !strings.Contains(err.Error(), "user") {
				t.Fatalf("scope change should be refused: %v", err)
			}
			if _, err := os.Stat(calls); !os.IsNotExist(err) {
				t.Fatalf("scope check must precede any systemctl calls: %v", err)
			}
			if err := r.Run(t.Context(), []string{"--plain"}); err != nil {
				t.Fatalf("unexpected prompt or upgrade failure: %v; output: %s", err, &output)
			}
			if input.Len() != len("unread\n") || !strings.Contains(output.String(), "Already configured ("+role+", user): http://127.0.0.1:8460") ||
				!strings.Contains(output.String(), "Running syncem v2.5.1") {
				t.Fatalf("unexpected rerun: %s", &output)
			}
			b, err := os.ReadFile(calls)
			if err != nil || !strings.Contains(string(b), "--user --no-ask-password try-restart -- syncem.service\n") {
				t.Fatalf("user service did not restart: %s (%v)", b, err)
			}
			info, err := os.Stat(conf)
			if err != nil || info.Mode().Perm() != 0o700 {
				t.Fatalf("config directory must be private: %v (%v)", info, err)
			}
		})
	}
}

func TestSetupRerunLegacyLogin(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("systemd requires Linux")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "systemctl"), []byte("#!/bin/sh\nprintf 'ActiveState=inactive\\n'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, tc := range []struct {
		scope  string
		seeded bool
	}{{"user", true}, {"user", false}, {"system", true}, {"system", false}} {
		t.Run(fmt.Sprintf("%s/accounts=%v", tc.scope, tc.seeded), func(t *testing.T) {
			home := t.TempDir()
			state := filepath.Join(home, "custom-state")
			ctrl, err := control.Open(filepath.Join(state, "control.json"), "test", time.Now)
			if err != nil {
				t.Fatal(err)
			}
			if tc.seeded {
				if ok, err := ctrl.Seed("admin", "current-password"); err != nil || !ok {
					t.Fatalf("seed first admin: %v", err)
				}
			}
			const legacy = "# Login for the web page and for `syncem login`. A new password signs out every device.\r\n" +
				"SYNCEM_USER=old-login\r\nSYNCEM_PASSWORD=old-password\r\n"
			before := "# Keep this comment\r\n\r\n"
			after := "\r\nSYNCEM_STATE_DIR=" + state + "\r\nSYNCEM_PASSWORD_FILE=/keep/this/path\r\nSYNCEM_ADDR=:8460"
			confDir := filepath.Join(home, ".config", "syncem")
			path := filepath.Join(confDir, "server.env")
			if tc.scope == "system" {
				confDir = filepath.Join(home, "etc", "syncem")
				path = filepath.Join(confDir, "syncem.env")
			}
			if err := control.WriteFileAtomic(path, []byte(before+legacy+after)); err != nil {
				t.Fatal(err)
			}
			var output bytes.Buffer
			r := Runner{Home: home, Output: &output}
			if tc.scope == "user" {
				if err := control.WriteFileAtomic(filepath.Join(userUnitDir(home), nodeUnit), []byte("[Service]\n")); err != nil {
					t.Fatal(err)
				}
				if err := r.Run(t.Context(), []string{"--non-interactive"}); err != nil {
					t.Fatal(err)
				}
			} else {
				s := service{scope: tc.scope, confDir: confDir}
				s.setFilePaths()
				if err := r.configureExisting(t.Context(), form{out: &output}, options{scope: tc.scope}, s); err != nil {
					t.Fatal(err)
				}
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			want := before + legacy + after
			if tc.seeded {
				want = before + after
			}
			if string(got) != want {
				t.Fatal("env file did not preserve exactly the expected lines")
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("env file must be private: %v (%v)", info, err)
			}
			if strings.Contains(output.String(), "old-login") || strings.Contains(output.String(), "old-password") {
				t.Fatal("setup printed legacy credentials")
			}
			if got := strings.Count(output.String(), "Removed old login lines"); (tc.seeded && got != 1) || (!tc.seeded && got != 0) {
				t.Fatalf("unexpected removal notice: %s", &output)
			}
		})
	}
}

func writeTestEnv(t *testing.T, home, contents string) {
	t.Helper()
	if err := control.WriteFileAtomic(filepath.Join(home, ".config", "syncem", "server.env"), []byte(contents)); err != nil {
		t.Fatal(err)
	}
}

func TestSetupNoPromptWithTerminal(t *testing.T) {
	for _, tc := range []struct {
		name string
		ci   bool
		args []string
	}{
		{"CI", true, []string{"--yes"}},
		{"flag", false, []string{"--non-interactive"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			input := strings.NewReader("1\n")
			r := Runner{Input: input, Output: &output, Terminal: true, CI: tc.ci}
			err := r.Run(t.Context(), tc.args)
			if err == nil || !strings.Contains(err.Error(), "--role") || input.Len() != 2 || output.Len() != 0 {
				t.Fatalf("setup touched the terminal: err=%v output=%q", err, &output)
			}
		})
	}
}

func TestSetupNonInteractive(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		missing string
	}{
		{[]string{"--yes"}, "--role"},
		{[]string{"--role", "cli"}, "--server"},
		{[]string{"--role", "cli", "--skip-login"}, ""},
		{[]string{"--role", "host", "--yes"}, "--service"},
		{[]string{"--role", "host", "--service", "user", "--yes"}, "--admin"},
		{[]string{"--role", "host", "--service", "user", "--admin", "named", "--yes"}, "--admin-password-file"},
		{[]string{"--role", "join", "--service", "user", "--yes"}, "--join"},
	} {
		var output bytes.Buffer
		r := Runner{Output: &output, Home: t.TempDir()}
		err := r.Run(t.Context(), tc.args)
		if tc.missing == "" && err != nil || tc.missing != "" && (err == nil || !strings.Contains(err.Error(), tc.missing)) {
			t.Errorf("%v: got %v, want missing flag %q", tc.args, err, tc.missing)
		}
		if strings.Contains(output.String(), "What is this machine for?") {
			t.Fatalf("unexpected prompt: %s", &output)
		}
	}
}
