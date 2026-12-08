package control

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/token"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func open(t *testing.T) (*Service, *clock, string) {
	t.Helper()
	c := &clock{t: time.Unix(1_800_000_000, 0)}
	file := filepath.Join(t.TempDir(), "control.json")
	s, err := Open(file, "pc", c.now)
	if err != nil {
		t.Fatal(err)
	}
	return s, c, file
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestSetupAndLogin(t *testing.T) {
	s, _, file := open(t)
	if !s.NeedsSetup() {
		t.Fatal("a new cluster needs setup")
	}
	if _, err := s.Setup("wrong", "admin", "password1"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("wrong code: %v", err)
	}
	admin := must[policy.User](t)(s.Setup(s.SetupCode(), "Admin", "password1"))
	if admin.Name != "admin" || admin.Role != policy.RoleAdmin {
		t.Fatalf("admin = %+v", admin)
	}
	if _, err := s.Setup(s.SetupCode(), "two", "password1"); !errors.Is(err, ErrSetupDone) {
		t.Fatalf("second setup: %v", err)
	}
	if _, err := s.Login("admin", "nope-nope"); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("bad password: %v", err)
	}
	if _, err := s.Login("ghost", "password1"); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("unknown user: %v", err)
	}
	must[policy.User](t)(s.Login("ADMIN", "password1"))

	// The state survives a restart with the same key and cluster.
	again, err := Open(file, "pc", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if again.ClusterID() != s.ClusterID() || again.NeedsSetup() {
		t.Fatal("state not kept")
	}
	if seeded, _ := again.Seed("x", "password1"); seeded {
		t.Fatal("seed must not add a user to a set-up cluster")
	}
}

func TestStoredSingleScopeKeepsItsToken(t *testing.T) {
	s, c, file := open(t)
	u := must[policy.User](t)(s.Setup(s.SetupCode(), "admin", "password1"))
	grant := policy.Grant{UserID: u.ID, NodeID: s.NodeID(), Path: "Archive", Access: policy.Read}
	signed, issued, err := s.NewSession(u.ID, policy.KindAPI, "agent", 0, []policy.Grant{grant}, "")
	if err != nil {
		t.Fatal(err)
	}
	old := must[*state](t)(load(file))
	old.Sessions[0].Scopes = nil
	old.Sessions[0].Scope = &grant
	if err := save(file, old); err != nil {
		t.Fatal(err)
	}
	reopened := must[*Service](t)(Open(file, "pc", c.now))
	pol := reopened.Policy()
	claims, err := token.Verify(pol.ControlKey, signed)
	if err != nil || claims.Session != issued.ID || claims.Cluster != pol.ClusterID {
		t.Fatalf("old token no longer verifies: %+v %v", claims, err)
	}
	sess, ok := pol.Session(claims.Session)
	if !ok || !sess.Scoped() || len(sess.AccessScopes()) != 1 || sess.AccessScopes()[0] != grant {
		t.Fatalf("old session has wrong scopes: %+v", sess)
	}
	v := pol.View(u, reopened.NodeID(), sess.AccessScopes())
	if !v.Can("Archive/file", false) || v.Can("Archive/file", true) || v.Can("Private/file", false) {
		t.Fatal("old session lost its read-only folder restriction")
	}
}

func TestOlderNodesDoNotReadMultiScopeTokensAsUnscoped(t *testing.T) {
	s, _, _ := open(t)
	u := must[policy.User](t)(s.Setup(s.SetupCode(), "admin", "password1"))
	_, sess, err := s.NewSession(u.ID, policy.KindAPI, "agent", 0, []policy.Grant{
		{NodeID: s.NodeID(), Path: "Archive", Access: policy.Read},
		{NodeID: s.NodeID(), Path: "Drop", Access: policy.Write},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	wire := must[[]byte](t)(json.Marshal(sess))
	var legacy struct {
		Scope *policy.Grant `json:"scope"`
	}
	if err := json.Unmarshal(wire, &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.Scope == nil || legacy.Scope.NodeID != "" {
		t.Fatalf("older node would not deny the token everywhere: %s", wire)
	}
}

func TestSessionsAndRevocation(t *testing.T) {
	s, c, _ := open(t)
	admin := must[policy.User](t)(s.Setup(s.SetupCode(), "admin", "password1"))
	tok, sess, err := s.NewSession(admin.ID, policy.KindBrowser, "Firefox", time.Hour, nil, "1.2.3.4")
	if err != nil {
		t.Fatal(err)
	}
	claims, err := token.Verify(s.Policy().ControlKey, tok)
	if err != nil || claims.Session != sess.ID || claims.User != admin.ID || claims.Cluster != s.ClusterID() {
		t.Fatalf("claims = %+v, %v", claims, err)
	}
	if _, ok := s.Policy().Session(sess.ID); !ok {
		t.Fatal("session not published")
	}
	_, api, _ := s.NewSession(admin.ID, policy.KindAPI, "agent", 0, nil, "")

	// Changing the password ends every session.
	if err := s.ChangePassword(admin.ID, "wrong-old", "password2"); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("wrong old password: %v", err)
	}
	if err := s.ChangePassword(admin.ID, "password1", "password2"); err != nil {
		t.Fatal(err)
	}
	p := s.Policy()
	if _, ok := p.Session(sess.ID); ok {
		t.Fatal("browser session survived a password change")
	}
	if _, ok := p.Session(api.ID); ok {
		t.Fatal("API session survived a password change")
	}

	// Expired sessions are pruned at the next publish.
	_, short, _ := s.NewSession(admin.ID, policy.KindBrowser, "", time.Minute, nil, "")
	c.t = c.t.Add(2 * time.Minute)
	_, _, _ = s.NewSession(admin.ID, policy.KindAPI, "", 0, nil, "")
	if _, ok := s.Policy().Session(short.ID); ok {
		t.Fatal("expired session kept")
	}
}

func TestInvitesAndGrants(t *testing.T) {
	s, _, _ := open(t)
	admin := must[policy.User](t)(s.Setup(s.SetupCode(), "admin", "password1"))
	node := s.SelfNode()

	if _, _, err := s.CreateInvite(InviteSpec{Name: "admin"}); !errors.Is(err, ErrExists) {
		t.Fatalf("invite for an existing name: %v", err)
	}
	if _, _, err := s.CreateInvite(InviteSpec{Name: "lan", Grants: []policy.Grant{{NodeID: "nope", Path: "x", Access: policy.Read}}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("grant on unknown node: %v", err)
	}
	tok, _, err := s.CreateInvite(InviteSpec{Name: "Lan", Grants: []policy.Grant{{NodeID: node, Path: "/Photos/", Access: policy.Write, Quota: 1 << 30}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AcceptInvite(tok, "short"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("short password: %v", err)
	}
	lan := must[policy.User](t)(s.AcceptInvite(tok, "password1"))
	if lan.Name != "lan" || lan.Role != policy.RoleMember {
		t.Fatalf("lan = %+v", lan)
	}
	if _, err := s.AcceptInvite(tok, "password1"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("invite used twice: %v", err)
	}
	v := s.Policy().View(lan, node, nil)
	if !v.Can("Photos/a.jpg", true) || v.Can("Other", false) {
		t.Fatalf("view = %+v", v)
	}

	// A reset invite sets a new password and ends the user's sessions.
	_, sess, _ := s.NewSession(lan.ID, policy.KindBrowser, "", time.Hour, nil, "")
	reset, _, err := s.CreateInvite(InviteSpec{UserID: lan.ID})
	if err != nil {
		t.Fatal(err)
	}
	must[policy.User](t)(s.AcceptInvite(reset, "password9"))
	if _, ok := s.Policy().Session(sess.ID); ok {
		t.Fatal("session survived a reset")
	}
	must[policy.User](t)(s.Login("lan", "password9"))

	// The last admin cannot be locked, demoted or deleted.
	yes, member := true, policy.RoleMember
	if err := s.UpdateUser(admin.ID, UserUpdate{Locked: &yes}); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("lock last admin: %v", err)
	}
	if err := s.UpdateUser(admin.ID, UserUpdate{Role: &member}); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("demote last admin: %v", err)
	}
	if err := s.DeleteUser(admin.ID); !errors.Is(err, ErrLastAdmin) {
		t.Fatalf("delete last admin: %v", err)
	}
	// Locking a member ends their sessions and blocks login.
	_, sess, _ = s.NewSession(lan.ID, policy.KindBrowser, "", time.Hour, nil, "")
	if err := s.UpdateUser(lan.ID, UserUpdate{Locked: &yes}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Policy().Session(sess.ID); ok {
		t.Fatal("session survived a lock")
	}
	if _, err := s.Login("lan", "password9"); !errors.Is(err, ErrBadCredentials) {
		t.Fatalf("locked login: %v", err)
	}
	if err := s.DeleteUser(lan.ID); err != nil {
		t.Fatal(err)
	}
	if len(s.Policy().Grants) != 0 {
		t.Fatal("grants of a deleted user kept")
	}
}

func TestJoinAndPolicyFeed(t *testing.T) {
	s, _, _ := open(t)
	admin := must[policy.User](t)(s.Setup(s.SetupCode(), "admin", "password1"))
	if _, _, err := s.CreateJoinCode(nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("join code without addresses: %v", err)
	}
	code, _, err := s.CreateJoinCode([]string{"https://pc.example"})
	if err != nil {
		t.Fatal(err)
	}
	jc, err := ParseJoinCode(code)
	if err != nil || jc.ClusterID != s.ClusterID() || jc.URLs[0] != "https://pc.example" {
		t.Fatalf("join code = %+v, %v", jc, err)
	}
	link, err := ParseJoinCode(" https://another.example" + JoinPath + "#" + code + " ")
	if err != nil || link.Secret != jc.Secret || len(link.URLs) != 1 || link.URLs[0] != jc.URLs[0] {
		t.Fatal("join link did not preserve the embedded code and its addresses")
	}
	for _, bad := range []string{
		"https://pc.example" + JoinPath + "?code=" + code,
		"https://pc.example/login#" + code,
		"ftp://pc.example" + JoinPath + "#" + code,
		"https://pc.example" + JoinPath + "#sj1.bad",
	} {
		if _, err := ParseJoinCode(bad); !errors.Is(err, ErrBadCode) {
			t.Fatal("accepted invalid join input")
		}
	}
	if _, err := s.Join("wrong", "laptop", nil, "", JoinRelay{}); !errors.Is(err, ErrBadCode) {
		t.Fatalf("wrong join secret: %v", err)
	}
	j, err := s.Join(jc.Secret, "laptop", []policy.Addr{{URL: "https://laptop.example", Kind: "relay"}}, "v2", JoinRelay{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Join(jc.Secret, "again", nil, "", JoinRelay{}); !errors.Is(err, ErrBadCode) {
		t.Fatalf("join code used twice: %v", err)
	}
	if !s.NodeAuth(j.NodeID, j.NodeSecret) || s.NodeAuth(j.NodeID, "nope") {
		t.Fatal("node auth")
	}
	// A machine with a name already in use gets a number.
	code2, _, err := s.CreateJoinCode([]string{"https://pc.example"})
	if err != nil {
		t.Fatal(err)
	}
	jc2, _ := ParseJoinCode(code2)
	j2, err := s.Join(jc2.Secret, "PC", nil, "", JoinRelay{})
	if err != nil || j2.Name != "PC 2" {
		t.Fatalf("same name: %+v %v", j2, err)
	}
	// Renaming to a name in use also gets a number, and keeps it on later heartbeats.
	for range 2 {
		if err := s.Heartbeat(j2.NodeID, "laptop", nil, "", false); err != nil {
			t.Fatal(err)
		}
		if n, _ := s.Policy().Node(j2.NodeID); n.Name != "laptop 2" {
			t.Fatalf("renamed to a taken name: %q", n.Name)
		}
	}

	// A waiting node wakes up with only its own grants.
	before := s.Policy().Version
	got := make(chan *policy.Policy, 1)
	go func() { got <- s.WaitPolicy(context.Background(), j.NodeID, before) }()
	time.Sleep(20 * time.Millisecond)
	if err := s.SetGrants(admin.ID, []policy.Grant{
		{NodeID: j.NodeID, Path: "Drop", Access: policy.Write},
		{NodeID: s.SelfNode(), Path: "x", Access: policy.Read},
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-got:
		if p.Version <= before || len(p.Grants) != 2 || p.Grants[0] != (policy.Grant{UserID: admin.ID, NodeID: j.NodeID, Path: "Drop", Access: policy.Write}) ||
			p.Grants[1] != (policy.Grant{UserID: admin.ID, NodeID: s.SelfNode()}) {
			t.Fatalf("policy for node = %+v", p.Grants)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("waiting node not woken")
	}

	// A warning changes the diagram without publishing a new policy.
	v := s.Policy().Version
	if err := s.Heartbeat(j.NodeID, "laptop", []policy.Addr{{URL: "https://laptop.example", Kind: "relay"}}, "v2", true); err != nil {
		t.Fatal(err)
	}
	if s.Policy().Version != v {
		t.Fatal("access warning published a new policy")
	}
	if !s.Online(j.NodeID) {
		t.Fatal("node should be online after a heartbeat")
	}
	for _, n := range s.Nodes() {
		if n.AccessWarning != (n.ID == j.NodeID) {
			t.Fatalf("unexpected access warning: %+v", n)
		}
	}
	if err := s.RemoveNode(j.NodeID); err != nil {
		t.Fatal(err)
	}
	if s.NodeAuth(j.NodeID, j.NodeSecret) || len(s.Policy().View(admin, j.NodeID, nil).Grants) != 0 {
		t.Fatal("removed node kept")
	}
}

func TestExpiredInviteFreesTheName(t *testing.T) {
	s, c, _ := open(t)
	must[policy.User](t)(s.Setup(s.SetupCode(), "admin", "password1"))
	if _, _, err := s.CreateInvite(InviteSpec{Name: "mai"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.CreateInvite(InviteSpec{Name: "mai"}); !errors.Is(err, ErrExists) {
		t.Fatalf("second live invite: %v", err)
	}
	c.t = c.t.Add(8 * 24 * time.Hour)
	if _, _, err := s.CreateInvite(InviteSpec{Name: "mai"}); err != nil {
		t.Fatalf("invite after the first expired: %v", err)
	}
}
