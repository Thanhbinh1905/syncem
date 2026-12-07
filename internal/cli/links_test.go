package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/cli"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
)

func TestCLIPublicLinks(t *testing.T) {
	n := apptest.Start(t, apptest.Options{Domain: "files.example.test"})
	if err := os.MkdirAll(filepath.Join(n.Root, "Share"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(n.Root, "Share", "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	inv, _, err := n.App.Control.CreateInvite(control.InviteSpec{Name: "kim", Grants: []policy.Grant{{NodeID: n.App.NodeID, Path: "Share", Access: policy.Read}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.App.Control.AcceptInvite(inv, "password9"); err != nil {
		t.Fatal(err)
	}
	admin := newCLI(t, n.URL)
	if out, code := run(admin, apptest.Password+"\n", "login", "--user", apptest.Admin, "--password-stdin"); code != 0 {
		t.Fatalf("login: %s", out)
	}
	kim := newCLI(t, n.URL)
	if out, code := run(kim, "password9\n", "login", "--user", "kim", "--password-stdin"); code != 0 {
		t.Fatalf("login: %s", out)
	}

	if out, code := run(kim, "", "share", "Share/a.txt"); code == 0 || !strings.Contains(out, "link-option") {
		t.Fatalf("share without the option: exit %d\n%s", code, out)
	}
	if out, code := run(admin, "", "link-option", "kim", "/Share", "on"); code != 0 || !strings.Contains(out, "on") {
		t.Fatalf("link-option on: exit %d\n%s", code, out)
	}
	if u := n.App.Control.Users()[0]; u.Name != "kim" || !u.Grants[0].Links {
		t.Fatalf("the grant's option is still off: %+v", n.App.Control.Users())
	}
	if out, code := run(admin, "", "link-option", "kim", "/Elsewhere", "on"); code == 0 || !strings.Contains(out, "Share") {
		t.Errorf("link-option on a folder kim has no grant for: exit %d\n%s", code, out)
	}

	out, code := run(kim, "s3cret\n", "share", "Share/a.txt", "--expires", "1d", "--limit", "3", "--password-stdin", "--json")
	var created struct {
		URL  string `json:"url"`
		Link struct {
			ID       string `json:"id"`
			Limit    int64  `json:"limit"`
			Password bool   `json:"password"`
		} `json:"link"`
	}
	if err := json.Unmarshal([]byte(out), &created); code != 0 || err != nil {
		t.Fatalf("share: exit %d\n%s", code, out)
	}
	if !strings.HasPrefix(created.URL, "https://files.example.test/__syncem/s/") || created.Link.Limit != 3 || !created.Link.Password {
		t.Errorf("created %s", out)
	}
	if out, code := run(kim, "", "share", "Share/a.txt", "--expires", "2h"); code != cli.ExitUsage {
		t.Errorf("bad expiry: exit %d\n%s", code, out)
	}

	if out, _ := run(kim, "", "links"); !strings.Contains(out, created.Link.ID) || !strings.Contains(out, "Share/a.txt") || !strings.Contains(out, "0/3") {
		t.Errorf("links:\n%s", out)
	}
	if out, _ := run(admin, "", "links"); strings.Contains(out, created.Link.ID) {
		t.Errorf("admin's own links show kim's:\n%s", out)
	}
	if out, _ := run(admin, "", "links", "--all"); !strings.Contains(out, created.Link.ID) || !strings.Contains(out, "kim") {
		t.Errorf("links --all:\n%s", out)
	}
	if out, code := run(kim, "", "unshare", created.Link.ID); code != 0 {
		t.Fatalf("unshare: exit %d\n%s", code, out)
	}
	if out, _ := run(kim, "", "links"); strings.Contains(out, created.Link.ID) {
		t.Errorf("revoked link still listed:\n%s", out)
	}
	if out, code := run(kim, "", "unshare", created.Link.ID); code != cli.ExitNotFound {
		t.Errorf("unshare twice: exit %d\n%s", code, out)
	}
}

func TestCLIShareWithoutPublicAddress(t *testing.T) {
	app, dir := newApp(t)
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(app, apptest.Password+"\n", "login", "--user", apptest.Admin, "--password-stdin")
	out, code := run(app, "", "share", "a.txt")
	if code == 0 || !strings.Contains(out, "relay") || !strings.Contains(out, "#access-relay") {
		t.Errorf("share without a public address: exit %d\n%s", code, out)
	}
}
