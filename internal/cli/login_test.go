package cli_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/cli"
	"github.com/Thanhbinh1905/syncem/internal/config"
)

func TestDeviceLoginFromMember(t *testing.T) {
	control := apptest.Start(t, apptest.Options{})
	member := apptest.Start(t, apptest.Options{Join: control.JoinCode(t)})
	app := newCLI(t, member.URL)
	var declined bytes.Buffer
	app.Stderr = &declined
	if out, code := run(app, "n\n", "login"); code == cli.ExitOK || !strings.Contains(out, "not confirmed") || !strings.Contains(declined.String(), control.URL) {
		t.Fatalf("member discovery without confirmation: %d %s %s", code, out, declined.String())
	}

	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar, CheckRedirect: apptest.NoRedirect.CheckRedirect}
	res, err := browser.PostForm(control.URL+"/login", url.Values{"user": {apptest.Admin}, "password": {apptest.Password}})
	if err != nil || res.StatusCode != http.StatusSeeOther {
		t.Fatalf("browser login: %v, %v", res, err)
	}
	res.Body.Close()
	var approved, qrPrinted bool
	app.Terminal = true
	app.Stderr = lineWriter(func(s string) (int, error) {
		qrPrinted = qrPrinted || strings.ContainsAny(s, "█▀▄")
		_, code, ok := strings.Cut(s, "\nCode: ")
		if !ok {
			return len(s), nil
		}
		if !strings.Contains(s, control.URL+"/device") {
			t.Errorf("verification URL does not point at the control: %q", s)
		}
		body := fmt.Sprintf(`{"code":%q,"mode":"scoped","scopes":[{"node_id":%q,"path":"/"}]}`, strings.TrimSpace(code), member.App.NodeID)
		request, err := http.NewRequest(http.MethodPost, control.URL+"/api/device/decision", strings.NewReader(body))
		if err != nil {
			return 0, err
		}
		request.Header.Set("X-Syncem", "1")
		res, err := browser.Do(request)
		if err != nil {
			return 0, err
		}
		res.Body.Close()
		approved = res.StatusCode == http.StatusNoContent
		return len(s), nil
	})
	var out bytes.Buffer
	app.Stdout, app.Stdin = &out, strings.NewReader("yes\n")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if code := app.Run(ctx, []string{"login"}); code != cli.ExitOK || !approved || !qrPrinted {
		t.Fatalf("device login: %d %s, approved = %v, QR printed = %v", code, out.String(), approved, qrPrinted)
	}
	saved, err := config.LoadClient(app.ConfigPath, func(string) string { return "" })
	if err != nil || saved.Server != control.URL || saved.Token == "" || saved.ClusterID != control.App.Control.ClusterID() || len(saved.Controls) == 0 || saved.Expires == 0 {
		t.Fatalf("login did not save control, token, cluster and expiry: %v", err)
	}
}

type lineWriter func(string) (int, error)

func (f lineWriter) Write(p []byte) (int, error) { return f(string(p)) }

func TestLogoutForgetsRejectedToken(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	app := newCLI(t, n.URL)
	if err := config.SaveClient(app.ConfigPath, config.Client{
		Server: n.URL, Token: "invalid-token", ClusterID: n.App.Control.ClusterID(),
	}); err != nil {
		t.Fatal(err)
	}
	if out, code := run(app, "", "logout"); code != cli.ExitOK {
		t.Fatalf("logout after the server rejected the token: %d %s", code, out)
	}
	saved, err := config.LoadClient(app.ConfigPath, func(string) string { return "" })
	if err != nil || saved.Token != "" {
		t.Fatalf("logout did not clear the saved token; load error: %v", err)
	}
}

func TestSavedLoginChecksClusterAndFallsBack(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	app := newCLI(t, n.URL)
	secret := loginToken(t, n.URL)
	offline := httptest.NewServer(http.NotFoundHandler())
	offline.Close()
	if err := config.SaveClient(app.ConfigPath, config.Client{Server: offline.URL, Token: secret, ClusterID: n.App.Control.ClusterID(), Controls: []string{n.URL}}); err != nil {
		t.Fatal(err)
	}
	other := apptest.Start(t, apptest.Options{})
	wrong := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("sent the saved token to a different cluster")
		}
		other.App.Router.ServeHTTP(w, r)
	}))
	defer wrong.Close()
	load := func(override string) {
		t.Helper()
		var err error
		app.Config, err = config.LoadClient(app.ConfigPath, func(v string) string {
			if v == "SYNCEM_SERVER" {
				return override
			}
			return ""
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, address := range []string{"", wrong.URL, n.URL} {
		load(address)
		if out, code := run(app, "", "ls"); code != cli.ExitOK {
			t.Errorf("ls with override %q: %d %s", address, code, out)
		}
	}
	legacy := fmt.Sprintf(`{"server":%q,"token":%q,"user":%q}`, n.URL, secret, apptest.Admin)
	if err := os.WriteFile(app.ConfigPath, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	load(wrong.URL)
	if out, code := run(app, "", "ls"); code != cli.ExitOK {
		t.Errorf("ls with old config and incompatible override: %d %s", code, out)
	}
}
