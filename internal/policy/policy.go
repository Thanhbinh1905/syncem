// Package policy is what every node knows about the cluster: users, active
// sessions, grants and nodes, as published by the control. It also decides
// what a signed-in user may see and change on one node.
package policy

import (
	"crypto/ed25519"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Role is a user's role.
type Role string

const (
	RoleAdmin  Role = "admin"
	RoleMember Role = "member"
)

// Access is the level a grant gives.
type Access string

const (
	Read  Access = "read"
	Write Access = "write"
)

// Session kinds.
const (
	KindBrowser = "browser"
	KindAPI     = "api"
)

// User is an account, without its password.
type User struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Role   Role   `json:"role"`
	Locked bool   `json:"locked,omitempty"`
	Theme  string `json:"theme,omitempty"` // theme ID; empty for the default
	Lang   string `json:"lang,omitempty"`  // UI language code; empty follows the browser
}

// Grant gives one user access to one folder of one node. Path is root-relative,
// "." for the whole drive. Quota is in bytes; 0 means none. Links lets the user
// create public links to what the grant covers.
type Grant struct {
	UserID string `json:"user_id"`
	NodeID string `json:"node_id"`
	Path   string `json:"path"`
	Access Access `json:"access"`
	Quota  int64  `json:"quota,omitempty"`
	Links  bool   `json:"links,omitempty"`
}

// Session is an active login. Expires is Unix seconds, 0 for never.
type Session struct {
	ID      string  `json:"id"`
	UserID  string  `json:"user_id"`
	Kind    string  `json:"kind"`
	Expires int64   `json:"expires,omitempty"`
	Scopes  []Grant `json:"scopes,omitempty"`
	Scope   *Grant  `json:"scope,omitempty"`
}

// AccessScopes reads old sessions as a one-item list.
func (s Session) AccessScopes() []Grant {
	if len(s.Scopes) == 0 && s.Scope != nil {
		return []Grant{*s.Scope}
	}
	return s.Scopes
}

func (s Session) Scoped() bool { return len(s.Scopes) != 0 || s.Scope != nil }

// Addr is one way to reach a node.
type Addr struct {
	URL  string `json:"url"`
	Kind string `json:"kind"`          // tailscale, funnel, domain, relay, extra
	Via  string `json:"via,omitempty"` // relay: the relay server's host:port
}

// Node is one machine in the cluster.
type Node struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Addrs    []Addr `json:"addrs"`
	LastSeen int64  `json:"last_seen,omitempty"` // Unix seconds, as the control saw it
}

// Theme is a theme installed on the control, which every node serves.
type Theme struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
}

// Policy is one published version of the cluster state.
type Policy struct {
	Version     int64             `json:"version"`
	ClusterID   string            `json:"cluster_id"`
	ControlKey  ed25519.PublicKey `json:"control_key"`
	ControlNode string            `json:"control_node"`
	Users       []User            `json:"users"`
	Sessions    []Session         `json:"sessions"`
	Grants      []Grant           `json:"grants"`
	Nodes       []Node            `json:"nodes"`
	Themes      []Theme           `json:"themes,omitempty"`
	RelayName   string            `json:"relay_name,omitempty"`
	RelayCode   string            `json:"relay_code,omitempty"`

	users    map[string]User
	sessions map[string]Session
}

// Index builds the lookup maps. Call it once after decoding or building.
func (p *Policy) Index() *Policy {
	p.users = make(map[string]User, len(p.Users))
	for _, u := range p.Users {
		p.users[u.ID] = u
	}
	p.sessions = make(map[string]Session, len(p.Sessions))
	for _, s := range p.Sessions {
		p.sessions[s.ID] = s
	}
	return p
}

// User finds a user by ID.
func (p *Policy) User(id string) (User, bool) {
	u, ok := p.users[id]
	return u, ok
}

// Session finds an active session by ID.
func (p *Policy) Session(id string) (Session, bool) {
	s, ok := p.sessions[id]
	return s, ok
}

// Node finds a node by ID.
func (p *Policy) Node(id string) (Node, bool) {
	for _, n := range p.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return Node{}, false
}

// View is what one user may do on one node.
func (p *Policy) View(u User, nodeID string, scopes []Grant) View {
	v := View{Admin: u.Role == RoleAdmin, Scopes: scopes, NodeID: nodeID}
	for _, g := range p.Grants {
		if g.UserID == u.ID && g.NodeID == nodeID {
			v.Grants = append(v.Grants, g)
		}
	}
	return v
}

// Visible reports whether a user may see a node at all.
func (p *Policy) Visible(u User, nodeID string, scopes []Grant) bool {
	if len(scopes) != 0 && !slices.ContainsFunc(scopes, func(s Grant) bool { return s.NodeID == nodeID }) {
		return false
	}
	return u.Role == RoleAdmin || slices.ContainsFunc(p.Grants, func(g Grant) bool {
		return g.UserID == u.ID && g.NodeID == nodeID
	})
}

// View holds one user's grants on one node. Paths are root-relative with "."
// for the root, as files.Clean returns them.
type View struct {
	NodeID string
	Admin  bool
	Grants []Grant
	Scopes []Grant
	// Real resolves the symlinks in a path. When set, a user limited to some
	// folders must also be allowed on the path a symlink leads to.
	Real func(p string) (string, bool)
}

// ScopePath accepts a drive-relative folder with optional leading and trailing slashes.
func ScopePath(p string) (string, bool) {
	if p == "/" || p == "." {
		return ".", true
	}
	p = strings.TrimSuffix(strings.TrimPrefix(p, "/"), "/")
	return p, p != "." && fs.ValidPath(p) && !strings.ContainsAny(p, "\\\x00")
}

// Within reports whether p is g or inside it.
func Within(p, g string) bool {
	return g == "." || p == g || strings.HasPrefix(p, g+"/")
}

// Can reports whether the user may read (or, with write, change) p.
func (v View) Can(p string, write bool) bool {
	if !v.can(p, write) {
		return false
	}
	if v.Real == nil || (v.Admin && len(v.Scopes) == 0) {
		return true
	}
	real, ok := v.Real(p)
	return ok && (real == p || v.can(real, write))
}

func (v View) can(p string, write bool) bool {
	if len(v.Scopes) != 0 && !slices.ContainsFunc(v.Scopes, func(s Grant) bool {
		return s.NodeID == v.NodeID && Within(p, s.Path) && (!write || s.Access == Write)
	}) {
		return false
	}
	if v.Admin {
		return true
	}
	for _, g := range v.Grants {
		if Within(p, g.Path) && (!write || g.Access == Write) {
			return true
		}
	}
	return false
}

// CanChange reports whether p may be created, deleted or renamed: that needs
// write access to the folder holding it, so a granted folder itself stays put.
func (v View) CanChange(p string) bool {
	if p == "." {
		return false
	}
	return v.Can(path.Dir(p), true)
}

// CanLink reports whether the user may create a public link to p: an admin
// always may, a member only under a grant with Links on, which must also cover
// the place a symlink leads to. Scoped sessions may not.
func (v View) CanLink(p string) bool {
	if len(v.Scopes) != 0 || p == "." && !v.Admin {
		return false
	}
	if v.Admin {
		return true
	}
	if !v.linkable(p) {
		return false
	}
	if v.Real == nil {
		return true
	}
	real, ok := v.Real(p)
	return ok && v.linkable(real)
}

func (v View) linkable(p string) bool {
	for _, g := range v.Grants {
		if g.Links && Within(p, g.Path) {
			return true
		}
	}
	return false
}

// Navigable reports whether p may be shown: it is readable, or a folder on the
// way to something readable.
func (v View) Navigable(p string) bool {
	if v.Can(p, false) {
		return true
	}
	roots := v.roots()
	for _, g := range roots {
		if Within(g, p) {
			return true
		}
	}
	return false
}

// roots are the folders the user can read from, narrowed by the token's scopes.
func (v View) roots() []string {
	var out []string
	if v.Admin {
		out = []string{"."}
	} else {
		for _, g := range v.Grants {
			out = append(out, g.Path)
		}
	}
	if len(v.Scopes) == 0 {
		return out
	}
	var narrowed []string
	for _, s := range v.Scopes {
		if s.NodeID != v.NodeID {
			continue
		}
		for _, r := range out {
			switch {
			case Within(s.Path, r):
				narrowed = append(narrowed, s.Path)
			case Within(r, s.Path):
				narrowed = append(narrowed, r)
			}
		}
	}
	return narrowed
}

// Quota returns the most specific quota covering p: the folder it applies to and
// its limit in bytes. ok is false when no quota applies.
func (v View) Quota(p string) (folder string, limit int64, ok bool) {
	best := -1
	for _, g := range v.Grants {
		if d := depth(g.Path); g.Quota > 0 && Within(p, g.Path) && d > best {
			folder, limit, ok, best = g.Path, g.Quota, true, d
		}
	}
	return folder, limit, ok
}

func depth(p string) int {
	if p == "." {
		return 0
	}
	return strings.Count(p, "/") + 1
}
