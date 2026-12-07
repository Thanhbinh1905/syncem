package policy

import "testing"

func TestView(t *testing.T) {
	member := View{NodeID: "pc", Grants: []Grant{
		{UserID: "u", NodeID: "pc", Path: "Photos", Access: Write, Quota: 100},
		{UserID: "u", NodeID: "pc", Path: "Movies/2024", Access: Read},
	}}
	admin := View{NodeID: "pc", Admin: true}
	scoped := View{NodeID: "pc", Admin: true, Scopes: []Grant{{NodeID: "pc", Path: "Drop", Access: Write}}}
	scopedRO := View{NodeID: "pc", Grants: member.Grants, Scopes: []Grant{{NodeID: "pc", Path: "Photos/2025", Access: Read}}}
	otherNode := View{NodeID: "pc", Admin: true, Scopes: []Grant{{NodeID: "laptop", Path: ".", Access: Write}}}

	tests := []struct {
		name  string
		v     View
		p     string
		read  bool
		write bool
		nav   bool
		chg   bool
	}{
		{"granted folder", member, "Photos", true, true, true, false},
		{"inside granted", member, "Photos/a.jpg", true, true, true, true},
		{"sibling with same prefix", member, "Photos2", false, false, false, false},
		{"root is only navigable", member, ".", false, false, true, false},
		{"parent of a grant", member, "Movies", false, false, true, false},
		{"read-only grant", member, "Movies/2024/x.mp4", true, false, true, false},
		{"outside", member, "Secret/x", false, false, false, false},
		{"admin everywhere", admin, "Secret/x", true, true, true, true},
		{"admin cannot change root", admin, ".", true, true, true, false},
		{"scope inside", scoped, "Drop/x", true, true, true, true},
		{"scope outside", scoped, "Secret", false, false, false, false},
		{"scope parent navigable", scoped, ".", false, false, true, false},
		{"scope narrows to read", scopedRO, "Photos/2025/a", true, false, true, false},
		{"scope narrows grant", scopedRO, "Photos/2024", false, false, false, false},
		{"scope for another node", otherNode, "x", false, false, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.v.Can(tc.p, false); got != tc.read {
				t.Errorf("Can read = %v", got)
			}
			if got := tc.v.Can(tc.p, true); got != tc.write {
				t.Errorf("Can write = %v", got)
			}
			if got := tc.v.Navigable(tc.p); got != tc.nav {
				t.Errorf("Navigable = %v", got)
			}
			if got := tc.v.CanChange(tc.p); got != tc.chg {
				t.Errorf("CanChange = %v", got)
			}
		})
	}
}

func TestQuota(t *testing.T) {
	v := View{Grants: []Grant{
		{Path: ".", Quota: 1000},
		{Path: "a", Quota: 10},
		{Path: "a/b"},
	}}
	if f, l, ok := v.Quota("a/b/c"); !ok || f != "a" || l != 10 {
		t.Fatalf("Quota = %q %d %v", f, l, ok)
	}
	if f, l, ok := v.Quota("z"); !ok || f != "." || l != 1000 {
		t.Fatalf("Quota = %q %d %v", f, l, ok)
	}
	if _, _, ok := (View{}).Quota("z"); ok {
		t.Fatal("no grants should have no quota")
	}
}

func TestVisible(t *testing.T) {
	p := (&Policy{Grants: []Grant{{UserID: "u", NodeID: "pc", Path: "x", Access: Read}}}).Index()
	member := User{ID: "u", Role: RoleMember}
	if !p.Visible(member, "pc", nil) || p.Visible(member, "laptop", nil) {
		t.Fatal("member sees only nodes with grants")
	}
	if !p.Visible(User{ID: "a", Role: RoleAdmin}, "laptop", nil) {
		t.Fatal("admin sees every node")
	}
	if p.Visible(member, "pc", []Grant{{NodeID: "laptop"}}) {
		t.Fatal("a scope hides other nodes")
	}
}

func TestCanLink(t *testing.T) {
	member := View{NodeID: "pc", Grants: []Grant{
		{UserID: "u", NodeID: "pc", Path: "Share", Access: Read, Links: true},
		{UserID: "u", NodeID: "pc", Path: "Photos", Access: Write},
	}}
	links := map[string]string{"Share/out": "Photos/a", "Share/in": "Share/x"}
	withLinks := member
	withLinks.Real = func(p string) (string, bool) {
		for from, to := range links {
			if Within(p, from) {
				return to + p[len(from):], true
			}
		}
		return p, true
	}
	admin := View{NodeID: "pc", Admin: true}
	scoped := View{NodeID: "pc", Admin: true, Scopes: []Grant{{NodeID: "pc", Path: "Drop", Access: Write}}}
	tests := []struct {
		name string
		v    View
		p    string
		want bool
	}{
		{"read grant with links", member, "Share/a.txt", true},
		{"granted folder itself", member, "Share", true},
		{"write grant without links", member, "Photos/a.jpg", false},
		{"outside every grant", member, "Secret", false},
		{"root", member, ".", false},
		{"symlink leading out of a links grant", withLinks, "Share/out", false},
		{"symlink staying inside", withLinks, "Share/in", true},
		{"admin", admin, "Secret/x", true},
		{"scoped session", scoped, "Drop/x", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.v.CanLink(tc.p); got != tc.want {
				t.Errorf("CanLink(%q) = %v, want %v", tc.p, got, tc.want)
			}
		})
	}
}
