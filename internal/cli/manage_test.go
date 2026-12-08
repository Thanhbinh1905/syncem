package cli_test

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/cli"
	"github.com/Thanhbinh1905/syncem/internal/relay"
)

func managementCLI(t *testing.T, server string) *cli.App {
	t.Helper()
	a := newCLI(t, server)
	if out, code := run(a, apptest.Password+"\n", "login", "--user", apptest.Admin, "--password-stdin"); code != 0 {
		t.Fatalf("login: exit %d: %s", code, out)
	}
	a.Config.Server = server
	return a
}

func managementJSON(t *testing.T, a *cli.App, stdin string, result any, args ...string) {
	t.Helper()
	out, code := run(a, stdin, append(args, "--json")...)
	if code != 0 {
		t.Fatalf("%s: exit %d: %s", strings.Join(args, " "), code, out)
	}
	if err := json.Unmarshal([]byte(out), result); err != nil {
		t.Fatalf("%s: %v: %s", strings.Join(args, " "), err, out)
	}
}

func TestAXIManagement(t *testing.T) {
	control := apptest.Start(t, apptest.Options{Name: "control"})
	member := apptest.Start(t, apptest.Options{Name: "member", Join: control.JoinCode(t)})
	a := managementCLI(t, control.URL)
	call := func(op, fields, outcome string) map[string]any {
		t.Helper()
		out, code := run(a, `{"version":1,"op":"`+op+`"`+fields+`}`, "axi")
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil || code != 0 || got["outcome"] != outcome {
			t.Fatalf("%s: exit %d outcome %v (want %s), decode err=%v", op, code, got["outcome"], outcome, err)
		}
		return got
	}
	call("token_create", "", "refused")
	created := call("token_create", `,"scopes":[{"node_id":"`+member.App.NodeID+`","path":"/Drop","access":"read"}]`, "ok")
	id, _ := created["session"].(string)
	expires, _ := created["expires"].(float64)
	ttl := time.Until(time.Unix(int64(expires), 0))
	if id == "" || created["token"] == "" || created["server"] != control.URL || ttl < 89*24*time.Hour || ttl > 90*24*time.Hour {
		t.Fatal("expected a scoped token with the control address and 90-day default expiry")
	}
	listed := call("token_list", "", "ok")
	if len(listed["tokens"].([]any)) != 2 {
		t.Fatal("token not listed")
	}
	call("token_revoke", `,"id":"`+id+`"`, "ok")
	call("token_revoke", `,"id":"`+id+`"`, "refused")
	call("admin_user_list", "", "ok")
	call("admin_node_list", "", "ok")
	call("join_code_create", "", "ok")
	shown := call("access_show", `,"node":"member"`, "ok")
	if shown["node"] != member.App.NodeID {
		t.Fatal("access_show targeted the wrong node")
	}
	call("access_check", `,"node":"member"`, "ok")
}

func TestCLIJoinLink(t *testing.T) {
	control := apptest.Start(t, apptest.Options{Name: "control"})
	a := managementCLI(t, control.URL)
	var created struct {
		Code, URL      string
		InstallCommand string `json:"install_command"`
		Expires        int64
	}
	managementJSON(t, a, "", &created, "admin", "join-code", "create")
	if !strings.HasPrefix(created.Code, "sj1.") || created.URL != control.URL+"/__syncem/join#"+created.Code || !strings.Contains(created.InstallCommand, created.Code) || !strings.Contains(created.InstallCommand, "--join-stdin") || created.Expires <= time.Now().Unix() {
		t.Fatal("expected the one-use code, join link, stdin-based install command and expiry")
	}
	res, err := http.Get(created.URL)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || strings.Contains(string(body), created.Code) || res.Header.Get("Referrer-Policy") != "no-referrer" || !strings.Contains(string(body), "join.js") {
		t.Fatalf("join page: status=%s referrer=%s", res.Status, res.Header.Get("Referrer-Policy"))
	}
	member := apptest.Start(t, apptest.Options{Name: "member", Join: created.URL})
	if member.App.Member == nil {
		t.Fatal("join link did not join cluster")
	}
	var httpsLink struct{ URL string }
	managementJSON(t, a, "", &httpsLink, "admin", "join-code", "create", "--url", control.URL, "--url", "https://control.example.test")
	if !strings.HasPrefix(httpsLink.URL, "https://control.example.test/__syncem/join#sj1.") {
		t.Fatal("join link must prefer HTTPS")
	}
	out, code := run(a, "", "admin", "join-code", "create")
	if code != 0 || !strings.Contains(out, "code: sj1.") || !strings.Contains(out, "install_command:") || !strings.Contains(out, "/__syncem/join#sj1.") {
		t.Fatalf("terminal output missing code, link or command (exit %d)", code)
	}
	out, code = run(a, "", "--help")
	for _, group := range []string{"account", "token", "admin", "access", "theme"} {
		if code != 0 || !strings.Contains(out, group+" <command>") {
			t.Errorf("--help lacks %s", group)
		}
	}
}

func TestCLIAccess(t *testing.T) {
	control := apptest.Start(t, apptest.Options{Name: "control"})
	member := apptest.Start(t, apptest.Options{Name: "member", Join: control.JoinCode(t)})
	a := managementCLI(t, control.URL)
	var access struct {
		Node, Revision string
		Settings       struct {
			Name, Domain string
			TLSAddr      string `json:"tls_addr"`
			RelayHost    string `json:"relay_host"`
			RelayCode    string `json:"relay_code"`
			Extra        []string
		}
	}
	managementJSON(t, a, "", &access, "access", "show", "--node", member.App.NodeID)
	if access.Node != member.App.NodeID || access.Revision == "" {
		t.Fatalf("access show: %+v", access)
	}
	managementJSON(t, a, "", &access, "access", "set", "--node", member.App.NodeID, "--name", "other", "--domain", "files.example.test", "--tls-port", "54443", "--address", member.URL)
	if s := access.Settings; s.Name != "other" || s.Domain != "files.example.test" || s.TLSAddr != ":54443" || len(s.Extra) != 1 || s.Extra[0] != member.URL {
		t.Fatalf("access set: %+v", s)
	}
	pairing := relay.Pairing{Addr: "localhost:1", Fingerprint: strings.Repeat("0", 64), Secret: "not-a-live-relay"}
	managementJSON(t, a, pairing.Encode()+"\n", &access, "access", "relay", "pair", "relay.example.test", "--code-stdin", "--node", member.App.NodeID)
	if access.Settings.RelayHost != "relay.example.test" || access.Settings.RelayCode != "" {
		t.Fatal("relay pairing did not store the host or disclosed its secret")
	}
	access.Settings.RelayHost = ""
	managementJSON(t, a, "", &access, "access", "set", "--node", member.App.NodeID, "--domain=", "--tls-port", "0", "--clear-addresses")
	if access.Settings.RelayHost != "relay.example.test" || access.Settings.RelayCode != "" {
		t.Fatal("unrelated Access update did not preserve relay pairing")
	}
	access.Settings.RelayHost = ""
	managementJSON(t, a, "", &access, "access", "relay", "disconnect", "--node", member.App.NodeID)
	if access.Settings.RelayHost != "" || !member.App.Runtime.Settings().RelayDisabled {
		t.Fatal("relay not disconnected")
	}
	var checked struct{ Results json.RawMessage }
	managementJSON(t, a, "", &checked, "access", "check", "--node", member.App.NodeID)
	if checked.Results == nil {
		t.Fatal("access check did not report results")
	}
}

func TestCLIAdmin(t *testing.T) {
	control := apptest.Start(t, apptest.Options{Name: "control"})
	member := apptest.Start(t, apptest.Options{Name: "member", Join: control.JoinCode(t)})
	a := managementCLI(t, member.URL)
	grants := `[{"node_id":"` + member.App.NodeID + `","path":"/Drop","access":"write","quota":1234,"links":true}]`
	type invite struct {
		Invite struct{ ID string }
		URL    string
	}
	var inv, cancel invite
	var ok map[string]any
	managementJSON(t, a, grants, &inv, "admin", "invite", "create", "guest", "--role", "member", "--grants-file", "-")
	managementJSON(t, a, "", &cancel, "admin", "invite", "create", "to-cancel")
	if !strings.HasPrefix(inv.URL, control.URL+"/invite/") || inv.Invite.ID == "" || cancel.Invite.ID == "" {
		t.Fatal("missing invite links or IDs")
	}
	var invites struct{ Invites []struct{ ID string } }
	managementJSON(t, a, "", &invites, "admin", "invite", "list")
	if len(invites.Invites) != 2 {
		t.Fatalf("invite list: %+v", invites)
	}
	managementJSON(t, a, "", &ok, "admin", "invite", "cancel", cancel.Invite.ID)
	res, err := http.Get(cancel.URL)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound {
		t.Fatalf("canceled invite: %s", res.Status)
	}
	req, err := http.NewRequest(http.MethodPost, inv.URL, strings.NewReader("password=password9&confirm=password9"))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err = apptest.NoRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusSeeOther {
		t.Fatalf("accept invite: %s", res.Status)
	}

	type user struct {
		ID, Name, Role string
		Locked         bool
		Grants         []struct {
			Quota  int
			Links  bool
			Access string
		}
	}
	findGuest := func() user {
		t.Helper()
		var users struct{ Users []user }
		managementJSON(t, a, "", &users, "admin", "user", "list")
		for _, u := range users.Users {
			if u.Name == "guest" {
				return u
			}
		}
		return user{}
	}
	u := findGuest()
	if u.ID == "" || u.Role != "member" || len(u.Grants) != 1 || u.Grants[0].Quota != 1234 || !u.Grants[0].Links {
		t.Fatalf("invited user: %+v", u)
	}
	guest := newCLI(t, member.URL)
	if out, code := run(guest, "password9\n", "login", "--user", "guest", "--password-stdin"); code != 0 {
		t.Fatalf("guest login: %d %s", code, out)
	}
	guest.Config.Server = member.URL
	apptest.WaitFor(t, "guest login on member", func() bool {
		_, code := run(guest, "", "ls")
		return code == 0
	})
	if out, code := run(guest, "", "admin", "user", "list"); code == 0 {
		t.Fatalf("member listed users: %s", out)
	}
	var session struct{ Current string }
	managementJSON(t, guest, "", &session, "account", "sessions", "list")
	var adminSessions struct{ Sessions []struct{ ID string } }
	managementJSON(t, a, "", &adminSessions, "admin", "session", "list")
	if len(adminSessions.Sessions) != 3 {
		t.Fatalf("admin sessions: %+v", adminSessions)
	}
	managementJSON(t, a, "", &ok, "admin", "session", "end", session.Current)
	if out, code := run(guest, "", "account", "sessions", "list"); code != cli.ExitAuth {
		t.Fatalf("guest session not ended: %d %s", code, out)
	}
	managementJSON(t, a, "", &ok, "admin", "user", "promote", u.ID)
	if got := findGuest(); got.Role != "admin" {
		t.Fatalf("promote: %+v", got)
	}
	managementJSON(t, a, "", &ok, "admin", "user", "demote", u.ID)
	if got := findGuest(); got.Role != "member" {
		t.Fatalf("demote: %+v", got)
	}
	managementJSON(t, a, "", &ok, "admin", "user", "lock", u.ID)
	if got := findGuest(); !got.Locked {
		t.Fatalf("lock: %+v", got)
	}
	managementJSON(t, a, "", &ok, "admin", "user", "unlock", u.ID)
	if got := findGuest(); got.Locked {
		t.Fatalf("unlock: %+v", got)
	}
	managementJSON(t, a, strings.Replace(grants, `"write"`, `"read"`, 1), &ok, "admin", "user", "grants", "set", u.ID, "--grants-file", "-")
	if got := findGuest(); len(got.Grants) != 1 || got.Grants[0].Access != "read" {
		t.Fatalf("set grants: %+v", got)
	}
	managementJSON(t, a, "", &ok, "admin", "invite", "create", "--reset", u.ID)
	managementJSON(t, a, "", &ok, "admin", "user", "delete", u.ID)
	if got := findGuest(); got.ID != "" {
		t.Fatalf("delete: %+v", got)
	}

	a = managementCLI(t, control.URL)
	managementJSON(t, a, "", &ok, "admin", "node", "relay-name", "member", "member.example.test")
	var nodes struct {
		Nodes []struct {
			ID        string
			RelayName string `json:"relay_name"`
		}
	}
	managementJSON(t, a, "", &nodes, "admin", "node", "list")
	if len(nodes.Nodes) != 2 {
		t.Fatalf("node list: %+v", nodes)
	}
	for _, n := range nodes.Nodes {
		if n.ID == member.App.NodeID && n.RelayName != "member.example.test" {
			t.Fatalf("relay-name: %+v", n)
		}
	}
	managementJSON(t, a, "", &ok, "admin", "node", "remove", member.App.NodeID)
	managementJSON(t, a, "", &nodes, "admin", "node", "list")
	if len(nodes.Nodes) != 1 || nodes.Nodes[0].ID != control.App.NodeID {
		t.Fatalf("node not removed: %+v", nodes)
	}
}

func TestCLIToken(t *testing.T) {
	control := apptest.Start(t, apptest.Options{Name: "control"})
	member := apptest.Start(t, apptest.Options{Name: "member", Join: control.JoinCode(t)})
	a := managementCLI(t, control.URL)
	var created struct {
		Token, Session, URL, User string
		Expires                   int64
	}
	managementJSON(t, a, "", &created, "token", "create", "--name", "mount", "--scope", "member:/Drop=read", "--scope", "control:/=write", "--expires", "7d", "--webdav")
	ttl := time.Until(time.Unix(created.Expires, 0))
	if created.Token == "" || created.Session == "" || created.URL != member.URL+"/dav/" || ttl < 6*24*time.Hour || ttl > 7*24*time.Hour {
		t.Fatalf("incomplete WebDAV credentials or wrong expiry: session=%q url=%q expires=%d", created.Session, created.URL, created.Expires)
	}
	if err := os.Mkdir(filepath.Join(member.Root, "Drop"), 0o755); err != nil {
		t.Fatal(err)
	}
	apptest.WaitFor(t, "WebDAV token on member", func() bool {
		req, err := http.NewRequest("PROPFIND", created.URL+"Drop/", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth(created.User, created.Token)
		req.Header.Set("Depth", "0")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode == http.StatusMultiStatus
	})
	scoped := newCLI(t, control.URL)
	scoped.Config.Token = created.Token
	if out, code := run(scoped, "", "account", "sessions", "list"); code == 0 || !strings.Contains(out, "not allowed") {
		t.Fatalf("scoped token managed account: %d %s", code, out)
	}
	var list struct {
		Tokens []struct {
			ID     string
			Scopes []struct {
				NodeID string `json:"node_id"`
			}
		}
	}
	managementJSON(t, a, "", &list, "token", "list")
	found := false
	for _, tok := range list.Tokens {
		if tok.ID == created.Session {
			found = len(tok.Scopes) == 2 && tok.Scopes[0].NodeID == member.App.NodeID
		}
	}
	if !found {
		t.Fatalf("token or scopes not listed: %+v", list)
	}
	var ok map[string]bool
	managementJSON(t, a, "", &ok, "token", "revoke", created.Session)
	if out, code := run(scoped, "", "ls"); code != cli.ExitAuth {
		t.Fatalf("revoked token: %d %s", code, out)
	}
	if out, code := run(a, "", "token", "create"); code != cli.ExitUsage {
		t.Fatalf("token create without explicit permission: exit %d output %s", code, out)
	}
	managementJSON(t, a, "", &created, "token", "create", "--full-account", "--expires", "never")
	if created.Expires != 0 {
		t.Fatalf("nonexpiring token has expiry %d", created.Expires)
	}
}

func TestCLIAccount(t *testing.T) {
	control := apptest.Start(t, apptest.Options{Name: "control"})
	member := apptest.Start(t, apptest.Options{Name: "member", Join: control.JoinCode(t)})
	a := managementCLI(t, member.URL)
	b := managementCLI(t, control.URL)
	var sessions struct{ Current string }
	managementJSON(t, b, "", &sessions, "account", "sessions", "list")
	if sessions.Current == "" {
		t.Fatal("no current session")
	}
	var ok map[string]bool
	managementJSON(t, a, "", &ok, "account", "sessions", "end", sessions.Current)
	if out, code := run(b, "", "account", "sessions", "list"); code != cli.ExitAuth {
		t.Fatalf("ended session: exit %d: %s", code, out)
	}
	managementJSON(t, a, apptest.Password+"\npassword2\n", &ok, "account", "password", "--password-stdin")
	if out, code := run(a, "", "account", "sessions", "list"); code != cli.ExitAuth {
		t.Fatalf("password change should end CLI session: exit %d: %s", code, out)
	}
	if out, code := run(a, "password2\n", "login", "--user", apptest.Admin, "--password-stdin"); code != 0 {
		t.Fatalf("login with new password: exit %d: %s", code, out)
	}
}
