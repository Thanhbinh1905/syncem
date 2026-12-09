// Package control is the cluster's control: it keeps users, sessions, grants,
// invites and nodes, signs login tokens and publishes the policy every node
// enforces.
package control

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/token"
)

var (
	ErrNotFound       = errors.New("not found")
	ErrExists         = errors.New("already exists")
	ErrInvalid        = errors.New("invalid input")
	ErrScopePath      = errors.New("invalid scope folder")
	ErrBadCredentials = errors.New("wrong user name or password")
	ErrBadCode        = errors.New("the code is wrong or has expired")
	ErrSetupDone      = errors.New("setup is already done")
	ErrLastAdmin      = errors.New("the cluster needs at least one admin who is not locked")
	ErrNodeUnknown    = errors.New("unknown node")
)

const DefaultTokenTTL = 90 * 24 * time.Hour

const (
	inviteTTL   = 7 * 24 * time.Hour
	joinCodeTTL = 24 * time.Hour
	minPassword = 8
)

// Service owns the control state. Every change bumps the policy version, saves
// the file and wakes nodes waiting for a new policy.
type Service struct {
	mu        sync.Mutex
	path      string
	st        *state
	key       ed25519.PrivateKey
	now       func() time.Time
	snap      atomic.Pointer[policy.Policy]
	changed   chan struct{}
	setupCode string
	dirty     bool
	devices   deviceFlow
}

// Open loads the control file, creating a new cluster with this node as its
// only node when there is none. selfName names that node.
func Open(file, selfName string, now func() time.Time) (*Service, error) {
	st, err := load(file)
	if err != nil {
		return nil, err
	}
	s := &Service{path: file, now: now, changed: make(chan struct{})}
	if st == nil {
		_, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		self := NewID()
		st = &state{
			ClusterID: NewID(),
			Key:       priv.Seed(),
			SelfNode:  self,
			Nodes:     []nodeRec{{ID: self, Name: selfName, Joined: now().Unix()}},
		}
	}
	if len(st.Key) != ed25519.SeedSize {
		return nil, fmt.Errorf("%s: bad key", file)
	}
	s.st = st
	s.key = ed25519.NewKeyFromSeed(st.Key)
	if err := s.publishLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

// ClusterID identifies the cluster.
func (s *Service) ClusterID() string { return s.st.ClusterID }

// SelfNode is the control's own node ID.
func (s *Service) SelfNode() string { return s.st.SelfNode }

// Policy is the current full policy.
func (s *Service) Policy() *policy.Policy { return s.snap.Load() }

// WaitPolicy returns the policy for a node once its version is above after, or
// the current one when ctx ends first.
func (s *Service) WaitPolicy(ctx context.Context, nodeID string, after int64) *policy.Policy {
	for {
		s.mu.Lock()
		p, ch := s.snap.Load(), s.changed
		var relayName string
		if n := s.nodeLocked(nodeID); n != nil {
			relayName = n.RelayName
		}
		s.mu.Unlock()
		if p.Version > after {
			return forNode(p, nodeID, relayName)
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return forNode(p, nodeID, relayName)
		}
	}
}

// forNode keeps the grants of one node in full. Of other nodes' grants it keeps
// only who may see which node, so the node can list machines without learning
// their folders.
func forNode(p *policy.Policy, nodeID, relayName string) *policy.Policy {
	q := *p
	q.RelayName = relayName
	q.Grants = nil
	seen := map[[2]string]bool{}
	for _, g := range p.Grants {
		switch k := [2]string{g.UserID, g.NodeID}; {
		case g.NodeID == nodeID:
			q.Grants = append(q.Grants, g)
		case !seen[k]:
			seen[k] = true
			q.Grants = append(q.Grants, policy.Grant{UserID: g.UserID, NodeID: g.NodeID})
		}
	}
	return &q
}

// publishLocked prunes expired records, bumps the version, swaps the snapshot
// and saves. The snapshot is swapped even when saving fails, so what nodes
// enforce never lags what the management pages show; Flush retries the save.
func (s *Service) publishLocked() error {
	now := s.now().Unix()
	s.st.Sessions = slices.DeleteFunc(s.st.Sessions, func(r sessionRec) bool { return r.Expires != 0 && r.Expires < now })
	s.st.Invites = slices.DeleteFunc(s.st.Invites, func(r inviteRec) bool { return r.Expires < now })
	s.st.JoinCodes = slices.DeleteFunc(s.st.JoinCodes, func(r joinRec) bool { return r.Expires < now })
	s.st.Version++
	p := &policy.Policy{
		Version:     s.st.Version,
		ClusterID:   s.st.ClusterID,
		ControlKey:  s.key.Public().(ed25519.PublicKey),
		ControlNode: s.st.SelfNode,
		Grants:      slices.Clone(s.st.Grants),
	}
	for _, u := range s.st.Users {
		p.Users = append(p.Users, policy.User{ID: u.ID, Name: u.Name, Role: u.Role, Locked: u.Locked, Theme: u.Theme, Lang: u.Lang})
	}
	for _, r := range s.st.Themes {
		p.Themes = append(p.Themes, policy.Theme{ID: r.ID, Hash: r.Hash})
	}
	for _, r := range s.st.Sessions {
		p.Sessions = append(p.Sessions, r.session())
	}
	for _, n := range s.st.Nodes {
		p.Nodes = append(p.Nodes, policy.Node{ID: n.ID, Name: n.Name, Addrs: n.Addrs})
	}
	s.snap.Store(p.Index())
	close(s.changed)
	s.changed = make(chan struct{})
	if err := save(s.path, s.st); err != nil {
		s.dirty = true
		return err
	}
	s.dirty = false
	return nil
}

// Flush saves last-seen times that changed since the last save.
func (s *Service) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.dirty {
		return nil
	}
	if err := save(s.path, s.st); err != nil {
		return err
	}
	s.dirty = false
	return nil
}

// --- setup and login ---

// NeedsSetup reports whether there is no user yet.
func (s *Service) NeedsSetup() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.st.Users) == 0
}

// SetupCode returns the one-time code the setup page asks for, creating it on first use.
func (s *Service) SetupCode() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.setupCode == "" {
		b := make([]byte, 5)
		_, _ = rand.Read(b)
		s.setupCode = strings.ToLower(idEncoding.EncodeToString(b))
	}
	return s.setupCode
}

// CheckSetupCode guards what only the machine's owner may do before setup:
// creating the first admin, or joining another cluster.
func (s *Service) CheckSetupCode(code string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.checkSetupCodeLocked(code)
}

func (s *Service) checkSetupCodeLocked(code string) error {
	if len(s.st.Users) > 0 {
		return ErrSetupDone
	}
	if s.setupCode == "" || subtle.ConstantTimeCompare([]byte(strings.ToLower(strings.TrimSpace(code))), []byte(s.setupCode)) != 1 {
		return ErrBadCode
	}
	return nil
}

// Setup creates the first admin.
func (s *Service) Setup(code, name, password string) (policy.User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkSetupCodeLocked(code); err != nil {
		return policy.User{}, err
	}
	u, err := s.addUserLocked(name, password, policy.RoleAdmin)
	if err != nil {
		return policy.User{}, err
	}
	s.setupCode = ""
	return u, s.publishLocked()
}

// Seed imports a v1 account as the first admin. It does nothing once a user exists.
func (s *Service) Seed(name, password string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.st.Users) > 0 {
		return false, nil
	}
	if _, err := s.addUserLocked(name, password, policy.RoleAdmin); err != nil {
		return false, err
	}
	return true, s.publishLocked()
}

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,31}$`)

// NormalizeName lowercases and trims a user name.
func NormalizeName(n string) string { return strings.ToLower(strings.TrimSpace(n)) }

func ValidUserName(name string) bool { return namePattern.MatchString(NormalizeName(name)) }

func ValidPassword(password string) bool { return len([]rune(password)) >= minPassword }

func (s *Service) addUserLocked(name, password string, role policy.Role) (policy.User, error) {
	name = NormalizeName(name)
	if !ValidUserName(name) {
		return policy.User{}, fmt.Errorf("%w: a user name has 1-32 lowercase letters, digits, dots, dashes or underscores", ErrInvalid)
	}
	if err := validPassword(password); err != nil {
		return policy.User{}, err
	}
	if s.userByNameLocked(name) != nil {
		return policy.User{}, fmt.Errorf("%w: user %s", ErrExists, name)
	}
	r := userRec{ID: NewID(), Name: name, Role: role, Hash: HashPassword(password), Created: s.now().Unix()}
	s.st.Users = append(s.st.Users, r)
	return policy.User{ID: r.ID, Name: r.Name, Role: r.Role}, nil
}

func validPassword(p string) error {
	if !ValidPassword(p) {
		return fmt.Errorf("%w: a password needs at least %d characters", ErrInvalid, minPassword)
	}
	return nil
}

func (s *Service) userByNameLocked(name string) *userRec {
	for i := range s.st.Users {
		if s.st.Users[i].Name == name {
			return &s.st.Users[i]
		}
	}
	return nil
}

func (s *Service) userLocked(id string) *userRec {
	for i := range s.st.Users {
		if s.st.Users[i].ID == id {
			return &s.st.Users[i]
		}
	}
	return nil
}

// Login checks a name and password. A locked user cannot log in.
func (s *Service) Login(name, password string) (policy.User, error) {
	s.mu.Lock()
	u := s.userByNameLocked(NormalizeName(name))
	hash := dummyHash
	if u != nil {
		hash = u.Hash
	}
	var out policy.User
	if u != nil {
		out = policy.User{ID: u.ID, Name: u.Name, Role: u.Role, Locked: u.Locked}
	}
	s.mu.Unlock()
	// Hashing is slow on purpose; do it outside the lock.
	if !CheckPassword(hash, password) || u == nil || out.Locked {
		return policy.User{}, ErrBadCredentials
	}
	return out, nil
}

// --- sessions ---

// NewSession starts a session and signs its token. ttl 0 means it never expires.
func (s *Service) NewSession(userID, kind, name string, ttl time.Duration, scopes []policy.Grant, ip string) (string, policy.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.newSessionLocked(userID, kind, name, ttl, scopes, ip)
}

func (s *Service) newSessionLocked(userID, kind, name string, ttl time.Duration, scopes []policy.Grant, ip string) (string, policy.Session, error) {
	u := s.userLocked(userID)
	if u == nil || u.Locked {
		return "", policy.Session{}, ErrNotFound
	}
	now := s.now()
	r := sessionRec{ID: NewID(), UserID: userID, Kind: kind, Name: truncate(name, 80), Created: now.Unix(), LastSeen: now.Unix(), LastIP: ip}
	for _, scope := range scopes {
		folder, ok := policy.ScopePath(strings.TrimSpace(scope.Path))
		if !ok {
			return "", policy.Session{}, ErrScopePath
		}
		g := policy.Grant{UserID: userID, NodeID: scope.NodeID, Path: folder, Access: scope.Access}
		if err := s.validateGrantLocked(g); err != nil {
			return "", policy.Session{}, err
		}
		r.Scopes = append(r.Scopes, g)
	}
	if len(r.Scopes) == 1 {
		r.Scope = &r.Scopes[0]
	} else if len(r.Scopes) > 1 {
		// Older nodes ignore scopes. A legacy scope for no node makes them deny access.
		r.Scope = &policy.Grant{UserID: userID, Path: ".", Access: policy.Read}
	}
	if ttl > 0 {
		r.Expires = now.Add(ttl).Unix()
	}
	s.st.Sessions = append(s.st.Sessions, r)
	if err := s.publishLocked(); err != nil {
		return "", policy.Session{}, err
	}
	sess := r.session()
	return s.signLocked(sess), sess, nil
}

const FolderLookupKind = "folder-lookup"

func FolderLookupID(nodeID, path string) string {
	return FolderLookupKind + ":" + nodeID + ":" + path
}

func (s *Service) SignFolderLookup(userID, nodeID, path string) string {
	return token.Sign(s.key, token.Claims{Cluster: s.ClusterID(), Session: FolderLookupID(nodeID, path), User: userID, Kind: FolderLookupKind, Expires: s.now().Add(10 * time.Second).Unix()})
}

func (s *Service) signLocked(sess policy.Session) string {
	return token.Sign(s.key, token.Claims{Cluster: s.st.ClusterID, Session: sess.ID, User: sess.UserID, Kind: sess.Kind,
		Expires: sess.Expires, PolicyVersion: s.Policy().Version})
}

// Touch records that a session was used.
func (s *Service) Touch(id, ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().Unix()
	for i := range s.st.Sessions {
		r := &s.st.Sessions[i]
		if r.ID == id {
			if now-r.LastSeen >= 60 || r.LastIP != ip {
				r.LastSeen, r.LastIP = now, ip
				s.dirty = true
			}
			return
		}
	}
}

// EndSession revokes one session. With owner set, only that user's session may be ended.
func (s *Service) EndSession(id, owner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.st.Sessions, func(r sessionRec) bool { return r.ID == id && (owner == "" || r.UserID == owner) })
	if i < 0 {
		return ErrNotFound
	}
	s.st.Sessions = slices.Delete(s.st.Sessions, i, i+1)
	return s.publishLocked()
}

func (s *Service) endUserSessionsLocked(userID string) {
	s.st.Sessions = slices.DeleteFunc(s.st.Sessions, func(r sessionRec) bool { return r.UserID == userID })
}

// SessionInfo describes a session for the UI.
type SessionInfo struct {
	ID       string         `json:"id"`
	UserID   string         `json:"user_id"`
	UserName string         `json:"user_name"`
	Kind     string         `json:"kind"`
	Name     string         `json:"name"`
	Created  int64          `json:"created"`
	Expires  int64          `json:"expires,omitempty"`
	LastSeen int64          `json:"last_seen,omitempty"`
	LastIP   string         `json:"last_ip,omitempty"`
	Scopes   []policy.Grant `json:"scopes,omitempty"`
}

// Sessions lists sessions, newest first; userID "" lists everyone's.
func (s *Service) Sessions(userID string) []SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []SessionInfo{}
	for _, r := range s.st.Sessions {
		if userID != "" && r.UserID != userID {
			continue
		}
		name := ""
		if u := s.userLocked(r.UserID); u != nil {
			name = u.Name
		}
		out = append(out, SessionInfo{ID: r.ID, UserID: r.UserID, UserName: name, Kind: r.Kind, Name: r.Name,
			Created: r.Created, Expires: r.Expires, LastSeen: r.LastSeen, LastIP: r.LastIP, Scopes: r.session().AccessScopes()})
	}
	slices.SortFunc(out, func(a, b SessionInfo) int { return int(b.Created - a.Created) })
	return out
}

// --- users ---

// UserInfo describes a user for the admin UI.
type UserInfo struct {
	policy.User
	Created int64          `json:"created"`
	Grants  []policy.Grant `json:"grants"`
}

// Users lists users by name.
func (s *Service) Users() []UserInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []UserInfo{}
	for _, u := range s.st.Users {
		info := UserInfo{User: policy.User{ID: u.ID, Name: u.Name, Role: u.Role, Locked: u.Locked}, Created: u.Created, Grants: []policy.Grant{}}
		for _, g := range s.st.Grants {
			if g.UserID == u.ID {
				info.Grants = append(info.Grants, g)
			}
		}
		out = append(out, info)
	}
	slices.SortFunc(out, func(a, b UserInfo) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// UserUpdate changes a user's role or lock; nil fields stay.
type UserUpdate struct {
	Role   *policy.Role `json:"role"`
	Locked *bool        `json:"locked"`
}

// UpdateUser applies an update. Locking or demoting ends the user's sessions when needed.
func (s *Service) UpdateUser(id string, upd UserUpdate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.userLocked(id)
	if u == nil {
		return ErrNotFound
	}
	next := *u
	if upd.Role != nil {
		if *upd.Role != policy.RoleAdmin && *upd.Role != policy.RoleMember {
			return fmt.Errorf("%w: role", ErrInvalid)
		}
		next.Role = *upd.Role
	}
	if upd.Locked != nil {
		next.Locked = *upd.Locked
	}
	if !s.activeAdminRemains(id, &next) {
		return ErrLastAdmin
	}
	*u = next
	if next.Locked {
		s.endUserSessionsLocked(id)
	}
	return s.publishLocked()
}

// activeAdminRemains reports whether an unlocked admin remains when user id
// becomes next, or is deleted when next is nil.
func (s *Service) activeAdminRemains(id string, next *userRec) bool {
	for _, u := range s.st.Users {
		if u.ID == id {
			if next == nil {
				continue
			}
			u = *next
		}
		if u.Role == policy.RoleAdmin && !u.Locked {
			return true
		}
	}
	return false
}

// DeleteUser removes a user with their grants, sessions and invites.
func (s *Service) DeleteUser(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.userLocked(id) == nil {
		return ErrNotFound
	}
	if !s.activeAdminRemains(id, nil) {
		return ErrLastAdmin
	}
	s.st.Users = slices.DeleteFunc(s.st.Users, func(u userRec) bool { return u.ID == id })
	s.st.Grants = slices.DeleteFunc(s.st.Grants, func(g policy.Grant) bool { return g.UserID == id })
	s.st.Invites = slices.DeleteFunc(s.st.Invites, func(r inviteRec) bool { return r.UserID == id })
	s.endUserSessionsLocked(id)
	return s.publishLocked()
}

// SetGrants replaces a user's grants.
func (s *Service) SetGrants(userID string, grants []policy.Grant) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.userLocked(userID) == nil {
		return ErrNotFound
	}
	clean := make([]policy.Grant, 0, len(grants))
	for _, g := range grants {
		g.UserID = userID
		c, err := s.cleanGrantLocked(g)
		if err != nil {
			return err
		}
		clean = append(clean, c)
	}
	s.st.Grants = slices.DeleteFunc(s.st.Grants, func(g policy.Grant) bool { return g.UserID == userID })
	s.st.Grants = append(s.st.Grants, clean...)
	return s.publishLocked()
}

// CleanPath turns a user-typed folder into a root-relative path, "." for the root.
func CleanPath(p string) string {
	c := strings.TrimPrefix(path.Clean("/"+strings.TrimSpace(p)), "/")
	if c == "" {
		return "."
	}
	return c
}

func (s *Service) cleanGrantLocked(g policy.Grant) (policy.Grant, error) {
	g.Path = CleanPath(g.Path)
	return g, s.validateGrantLocked(g)
}

func (s *Service) validateGrantLocked(g policy.Grant) error {
	if s.nodeLocked(g.NodeID) == nil {
		return fmt.Errorf("%w: unknown machine", ErrInvalid)
	}
	if g.Access != policy.Read && g.Access != policy.Write {
		return fmt.Errorf("%w: access must be read or write", ErrInvalid)
	}
	if g.Quota < 0 {
		return fmt.Errorf("%w: quota", ErrInvalid)
	}
	return nil
}

// ChangePassword sets a new password after checking the old one, and ends every
// session of the user. The caller starts a fresh session for the current browser.
func (s *Service) ChangePassword(userID, old, password string) error {
	if err := validPassword(password); err != nil {
		return err
	}
	s.mu.Lock()
	u := s.userLocked(userID)
	if u == nil {
		s.mu.Unlock()
		return ErrNotFound
	}
	hash := u.Hash
	s.mu.Unlock()
	if !CheckPassword(hash, old) {
		return ErrBadCredentials
	}
	newHash := HashPassword(password)
	s.mu.Lock()
	defer s.mu.Unlock()
	if u = s.userLocked(userID); u == nil {
		return ErrNotFound
	}
	u.Hash = newHash
	s.endUserSessionsLocked(userID)
	return s.publishLocked()
}

// --- invites ---

// InviteSpec is what an admin fills in. With UserID set it resets that user's password.
type InviteSpec struct {
	UserID string         `json:"user_id"`
	Name   string         `json:"name"`
	Role   policy.Role    `json:"role"`
	Grants []policy.Grant `json:"grants"`
}

// InviteInfo describes an open invite.
type InviteInfo struct {
	ID      string         `json:"id"`
	UserID  string         `json:"user_id,omitempty"`
	Name    string         `json:"name"`
	Role    policy.Role    `json:"role"`
	Grants  []policy.Grant `json:"grants,omitempty"`
	Created int64          `json:"created"`
	Expires int64          `json:"expires"`
}

// CreateInvite stores an invite and returns its secret token for the link.
func (s *Service) CreateInvite(spec InviteSpec) (string, InviteInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := inviteRec{ID: NewID(), Created: s.now().Unix(), Expires: s.now().Add(inviteTTL).Unix()}
	if spec.UserID != "" {
		u := s.userLocked(spec.UserID)
		if u == nil {
			return "", InviteInfo{}, ErrNotFound
		}
		r.UserID, r.Name, r.Role = u.ID, u.Name, u.Role
	} else {
		r.Name = NormalizeName(spec.Name)
		if !namePattern.MatchString(r.Name) {
			return "", InviteInfo{}, fmt.Errorf("%w: a user name has 1-32 lowercase letters, digits, dots, dashes or underscores", ErrInvalid)
		}
		if s.userByNameLocked(r.Name) != nil || slices.ContainsFunc(s.st.Invites, func(i inviteRec) bool { return i.UserID == "" && i.Name == r.Name && i.Expires >= r.Created }) {
			return "", InviteInfo{}, fmt.Errorf("%w: user %s", ErrExists, r.Name)
		}
		r.Role = spec.Role
		if r.Role == "" {
			r.Role = policy.RoleMember
		}
		if r.Role != policy.RoleAdmin && r.Role != policy.RoleMember {
			return "", InviteInfo{}, fmt.Errorf("%w: role", ErrInvalid)
		}
		for _, g := range spec.Grants {
			c, err := s.cleanGrantLocked(g)
			if err != nil {
				return "", InviteInfo{}, err
			}
			c.UserID = ""
			r.Grants = append(r.Grants, c)
		}
	}
	token := NewSecret()
	r.Hash = hashSecret(token)
	s.st.Invites = append(s.st.Invites, r)
	if err := s.publishLocked(); err != nil {
		return "", InviteInfo{}, err
	}
	return token, inviteInfo(r), nil
}

func inviteInfo(r inviteRec) InviteInfo {
	return InviteInfo{ID: r.ID, UserID: r.UserID, Name: r.Name, Role: r.Role, Grants: r.Grants, Created: r.Created, Expires: r.Expires}
}

func (s *Service) inviteLocked(token string) *inviteRec {
	h := hashSecret(token)
	now := s.now().Unix()
	for i := range s.st.Invites {
		r := &s.st.Invites[i]
		if subtle.ConstantTimeCompare([]byte(r.Hash), []byte(h)) == 1 && r.Expires >= now {
			return r
		}
	}
	return nil
}

// Invite looks up an open invite by its token.
func (s *Service) Invite(token string) (InviteInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.inviteLocked(token)
	if r == nil {
		return InviteInfo{}, ErrBadCode
	}
	return inviteInfo(*r), nil
}

// Invites lists open invites.
func (s *Service) Invites() []InviteInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []InviteInfo{}
	now := s.now().Unix()
	for _, r := range s.st.Invites {
		if r.Expires >= now {
			out = append(out, inviteInfo(r))
		}
	}
	return out
}

// DeleteInvite cancels an invite.
func (s *Service) DeleteInvite(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.st.Invites, func(r inviteRec) bool { return r.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	s.st.Invites = slices.Delete(s.st.Invites, i, i+1)
	return s.publishLocked()
}

// AcceptInvite creates the invited user, or sets the password of the user being
// reset, and uses up the invite.
func (s *Service) AcceptInvite(token, password string) (policy.User, error) {
	if err := validPassword(password); err != nil {
		return policy.User{}, err
	}
	hash := HashPassword(password)
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.inviteLocked(token)
	if r == nil {
		return policy.User{}, ErrBadCode
	}
	inv := *r
	var out policy.User
	if inv.UserID != "" {
		u := s.userLocked(inv.UserID)
		if u == nil {
			return policy.User{}, ErrBadCode
		}
		u.Hash = hash
		s.endUserSessionsLocked(u.ID)
		out = policy.User{ID: u.ID, Name: u.Name, Role: u.Role, Locked: u.Locked}
	} else {
		if s.userByNameLocked(inv.Name) != nil {
			return policy.User{}, fmt.Errorf("%w: user %s", ErrExists, inv.Name)
		}
		u := userRec{ID: NewID(), Name: inv.Name, Role: inv.Role, Hash: hash, Created: s.now().Unix()}
		s.st.Users = append(s.st.Users, u)
		for _, g := range inv.Grants {
			if s.nodeLocked(g.NodeID) != nil {
				g.UserID = u.ID
				s.st.Grants = append(s.st.Grants, g)
			}
		}
		out = policy.User{ID: u.ID, Name: u.Name, Role: u.Role}
	}
	s.st.Invites = slices.DeleteFunc(s.st.Invites, func(x inviteRec) bool { return x.ID == inv.ID })
	return out, s.publishLocked()
}

// --- nodes ---

func (s *Service) nodeLocked(id string) *nodeRec {
	for i := range s.st.Nodes {
		if s.st.Nodes[i].ID == id {
			return &s.st.Nodes[i]
		}
	}
	return nil
}

// NodeInfo describes a node for the Machines page.
type NodeInfo struct {
	policy.Node
	Joined        int64  `json:"joined"`
	Self          bool   `json:"self"`
	Online        bool   `json:"online"`
	Version       string `json:"version,omitempty"`
	RelayName     string `json:"relay_name,omitempty"`
	AccessWarning bool   `json:"access_warning,omitempty"`
}

// onlineWindow is how long after its last report a node counts as online.
const onlineWindow = 90 * time.Second

// Nodes lists nodes with their status.
func (s *Service) Nodes() []NodeInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	out := []NodeInfo{}
	for _, n := range s.st.Nodes {
		self := n.ID == s.st.SelfNode
		online := self || now.Sub(time.Unix(n.LastSeen, 0)) < onlineWindow
		out = append(out, NodeInfo{Node: policy.Node{ID: n.ID, Name: n.Name, Addrs: n.Addrs, LastSeen: n.LastSeen},
			Joined: n.Joined, Self: self, Online: online, Version: n.Version, RelayName: nodeRelayName(n), AccessWarning: online && n.AccessWarning})
	}
	return out
}

func nodeRelayName(n nodeRec) string {
	if n.RelayName != "" {
		return n.RelayName
	}
	return advertisedRelayName(n.Addrs)
}

func advertisedRelayName(addrs []policy.Addr) string {
	for _, a := range addrs {
		if a.Kind == "relay" {
			return strings.TrimPrefix(a.URL, "https://")
		}
	}
	return ""
}

// SetRelayName assigns the relay hostname a member should claim.
func (s *Service) SetRelayName(id, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.nodeLocked(id)
	if n == nil || id == s.st.SelfNode {
		return ErrNotFound
	}
	if s.relayNameTakenLocked(name, id) {
		return ErrRelayNameTaken
	}
	n.RelayName = name
	return s.publishLocked()
}

func (s *Service) relayNameTakenLocked(name, except string) bool {
	return slices.ContainsFunc(s.st.Nodes, func(n nodeRec) bool {
		return n.ID != except && (strings.EqualFold(n.RelayName, name) || strings.EqualFold(advertisedRelayName(n.Addrs), name))
	})
}

// Online reports whether a node reported recently. The control itself is always online.
func (s *Service) Online(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == s.st.SelfNode {
		return true
	}
	n := s.nodeLocked(id)
	return n != nil && s.now().Sub(time.Unix(n.LastSeen, 0)) < onlineWindow
}

// SetSelf updates the control's own node name and addresses.
func (s *Service) SetSelf(name string, addrs []policy.Addr, version string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updateNodeLocked(s.st.SelfNode, name, addrs, version, false)
}

func (s *Service) updateNodeLocked(id, name string, addrs []policy.Addr, version string, accessWarning bool) error {
	n := s.nodeLocked(id)
	if n == nil {
		return ErrNodeUnknown
	}
	n.LastSeen = s.now().Unix()
	n.Version = version
	n.AccessWarning = accessWarning
	s.dirty = true
	name = truncate(strings.TrimSpace(name), maxNodeName)
	if name == "" {
		name = n.Name
	}
	name = s.uniqueNameLocked(name, id)
	if addrs == nil {
		addrs = []policy.Addr{}
	}
	if n.Name == name && slices.Equal(n.Addrs, addrs) {
		return nil
	}
	n.Name, n.Addrs = name, addrs
	return s.publishLocked()
}

const maxNodeName = 63

// JoinCode is what an admin copies to a new machine.
type JoinCode struct {
	URLs      []string `json:"u"`
	Secret    string   `json:"s"`
	ClusterID string   `json:"c"`
}

const (
	joinPrefix = "sj1."
	JoinPath   = "/__syncem/join"
)

// Encode renders the code as one copyable string.
func (c JoinCode) Encode() string {
	b, _ := json.Marshal(c)
	return joinPrefix + base64.RawURLEncoding.EncodeToString(b)
}

// ParseJoinCode reads a bare code or a join link. Only addresses inside the code are used.
func ParseJoinCode(s string) (JoinCode, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, joinPrefix) {
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil ||
			u.Path != JoinPath || u.RawQuery != "" || u.ForceQuery || !strings.HasPrefix(u.Fragment, joinPrefix) {
			return JoinCode{}, ErrBadCode
		}
		s = u.Fragment
	}
	b, err := base64.RawURLEncoding.DecodeString(s[len(joinPrefix):])
	var c JoinCode
	if err != nil || json.Unmarshal(b, &c) != nil || c.Secret == "" || len(c.URLs) == 0 {
		return JoinCode{}, ErrBadCode
	}
	return c, nil
}

// CreateJoinCode makes a one-time code, valid for a day, that a new node joins
// with. urls are the control's addresses the new node will try in order.
func (s *Service) CreateJoinCode(urls []string) (string, int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(urls) == 0 {
		return "", 0, fmt.Errorf("%w: the control has no address another machine can reach", ErrInvalid)
	}
	secret := NewSecret()
	exp := s.now().Add(joinCodeTTL).Unix()
	s.st.JoinCodes = append(s.st.JoinCodes, joinRec{ID: NewID(), Hash: hashSecret(secret), Created: s.now().Unix(), Expires: exp})
	if err := s.publishLocked(); err != nil {
		return "", 0, err
	}
	return JoinCode{URLs: urls, Secret: secret, ClusterID: s.st.ClusterID}.Encode(), exp, nil
}

// Joined is what a new node receives.
type Joined struct {
	NodeID      string            `json:"node_id"`
	NodeSecret  string            `json:"node_secret"`
	ClusterID   string            `json:"cluster_id"`
	ControlKey  ed25519.PublicKey `json:"control_key"`
	ControlNode string            `json:"control_node"`
	Name        string            `json:"name"` // the asked name, made unique in the cluster
	RelayCode   string            `json:"relay_code,omitempty"`
	RelayName   string            `json:"relay_name,omitempty"`
}

// JoinRelay describes the control's relay and the member's preferred name.
type JoinRelay struct {
	Code, Domain, Name string
}

var ErrRelayNameTaken = errors.New("relay name is already assigned")

// Join uses up a join code and registers a node.
func (s *Service) Join(secret, name string, addrs []policy.Addr, version string, relay JoinRelay) (Joined, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := hashSecret(secret)
	now := s.now().Unix()
	i := slices.IndexFunc(s.st.JoinCodes, func(r joinRec) bool {
		return subtle.ConstantTimeCompare([]byte(r.Hash), []byte(h)) == 1 && r.Expires >= now
	})
	if i < 0 {
		return Joined{}, ErrBadCode
	}
	name = truncate(strings.TrimSpace(name), maxNodeName)
	if name == "" {
		name = "may-moi"
	}
	name = s.uniqueNameLocked(name, "")
	if addrs == nil {
		addrs = []policy.Addr{}
	}
	if relay.Code != "" {
		if relay.Name == "" {
			label := SanitizeNodeName(name)
			relay.Name = label + "." + relay.Domain
			for i := 2; s.relayNameTakenLocked(relay.Name, ""); i++ {
				suffix := fmt.Sprintf("-%d", i)
				relay.Name = strings.TrimRight(truncate(label, 63-len(suffix)), "-") + suffix + "." + relay.Domain
			}
		} else if s.relayNameTakenLocked(relay.Name, "") {
			return Joined{}, ErrRelayNameTaken
		}
	}
	s.st.JoinCodes = slices.Delete(s.st.JoinCodes, i, i+1)
	nodeSecret := NewSecret()
	n := nodeRec{ID: NewID(), Name: name, RelayName: relay.Name, SecretHash: hashSecret(nodeSecret), Addrs: addrs, Joined: now, LastSeen: now, Version: version}
	s.st.Nodes = append(s.st.Nodes, n)
	if err := s.publishLocked(); err != nil {
		return Joined{}, err
	}
	return Joined{NodeID: n.ID, NodeSecret: nodeSecret, ClusterID: s.st.ClusterID,
		ControlKey: s.key.Public().(ed25519.PublicKey), ControlNode: s.st.SelfNode, Name: name,
		RelayCode: relay.Code, RelayName: relay.Name}, nil
}

// uniqueNameLocked adds a number to name while another node has it, so two
// machines with the same host name stay apart.
func (s *Service) uniqueNameLocked(name, self string) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(s.st.Nodes, func(r nodeRec) bool { return r.ID != self && strings.EqualFold(r.Name, n) })
	}
	out := name
	for i := 2; taken(out); i++ {
		suffix := fmt.Sprintf(" %d", i)
		out = truncate(name, maxNodeName-len(suffix)) + suffix
	}
	return out
}

// NodeAuth checks a member node's secret.
func (s *Service) NodeAuth(id, secret string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.nodeLocked(id)
	if n == nil || n.SecretHash == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(n.SecretHash), []byte(hashSecret(secret))) == 1
}

// Heartbeat records a member node's name and addresses.
func (s *Service) Heartbeat(id, name string, addrs []policy.Addr, version string, accessWarning bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.updateNodeLocked(id, name, addrs, version, accessWarning)
}

// RemoveNode removes a member node and every grant on it.
func (s *Service) RemoveNode(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == s.st.SelfNode {
		return fmt.Errorf("%w: the control cannot remove itself", ErrInvalid)
	}
	if s.nodeLocked(id) == nil {
		return ErrNotFound
	}
	s.st.Nodes = slices.DeleteFunc(s.st.Nodes, func(n nodeRec) bool { return n.ID == id })
	s.st.Grants = slices.DeleteFunc(s.st.Grants, func(g policy.Grant) bool { return g.NodeID == id })
	s.st.Sessions = slices.DeleteFunc(s.st.Sessions, func(r sessionRec) bool {
		return slices.ContainsFunc(r.session().AccessScopes(), func(g policy.Grant) bool { return g.NodeID == id })
	})
	for i := range s.st.Invites {
		s.st.Invites[i].Grants = slices.DeleteFunc(s.st.Invites[i].Grants, func(g policy.Grant) bool { return g.NodeID == id })
	}
	return s.publishLocked()
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// NodeID is the control's own node ID; with Policy it lets the control
// authenticate requests like any member node.
func (s *Service) NodeID() string { return s.st.SelfNode }
