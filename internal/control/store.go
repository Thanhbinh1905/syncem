package control

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Thanhbinh1905/syncem/internal/policy"
)

// state is the control's file, kept in <state dir>/control.json.
type state struct {
	ClusterID string         `json:"cluster_id"`
	Key       []byte         `json:"key"` // ed25519 seed
	Version   int64          `json:"version"`
	SelfNode  string         `json:"self_node"`
	Users     []userRec      `json:"users"`
	Sessions  []sessionRec   `json:"sessions"`
	Grants    []policy.Grant `json:"grants"`
	Invites   []inviteRec    `json:"invites"`
	Nodes     []nodeRec      `json:"nodes"`
	JoinCodes []joinRec      `json:"join_codes"`
	Themes    []ThemeRec     `json:"themes,omitempty"`
}

type userRec struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Role    policy.Role `json:"role"`
	Hash    string      `json:"hash"`
	Locked  bool        `json:"locked,omitempty"`
	Created int64       `json:"created"`
	Theme   string      `json:"theme,omitempty"`
	Lang    string      `json:"lang,omitempty"`
}

type sessionRec struct {
	ID       string         `json:"id"`
	UserID   string         `json:"user_id"`
	Kind     string         `json:"kind"`
	Name     string         `json:"name"`
	Created  int64          `json:"created"`
	Expires  int64          `json:"expires,omitempty"`
	LastSeen int64          `json:"last_seen,omitempty"`
	LastIP   string         `json:"last_ip,omitempty"`
	Scopes   []policy.Grant `json:"scopes,omitempty"`
	Scope    *policy.Grant  `json:"scope,omitempty"`
}

func (r sessionRec) session() policy.Session {
	return policy.Session{ID: r.ID, UserID: r.UserID, Kind: r.Kind, Expires: r.Expires, Scopes: r.Scopes, Scope: r.Scope}
}

type inviteRec struct {
	ID      string         `json:"id"`
	Hash    string         `json:"hash"`
	UserID  string         `json:"user_id,omitempty"` // set for a password reset
	Name    string         `json:"name"`
	Role    policy.Role    `json:"role"`
	Grants  []policy.Grant `json:"grants,omitempty"`
	Created int64          `json:"created"`
	Expires int64          `json:"expires"`
}

type nodeRec struct {
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	RelayName     string        `json:"relay_name,omitempty"`
	SecretHash    string        `json:"secret_hash,omitempty"`
	Addrs         []policy.Addr `json:"addrs"`
	Joined        int64         `json:"joined"`
	LastSeen      int64         `json:"last_seen,omitempty"`
	Version       string        `json:"version,omitempty"`
	AccessWarning bool          `json:"access_warning,omitempty"`
}

type joinRec struct {
	ID      string `json:"id"`
	Hash    string `json:"hash"`
	Created int64  `json:"created"`
	Expires int64  `json:"expires"`
}

// HasAccounts checks an existing control without opening it for writes.
func HasAccounts(path string) (bool, error) {
	st, err := load(path)
	return st != nil && len(st.Users) != 0, err
}

func StoredClusterID(path string) (string, error) {
	st, err := load(path)
	if err != nil {
		return "", err
	}
	if st == nil {
		return "", os.ErrNotExist
	}
	return st.ClusterID, nil
}

func load(path string) (*state, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var st state
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &st, nil
}

func save(path string, st *state) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(path, append(b, '\n'))
}

// WriteFileAtomic replaces a file with owner-only permissions, never leaving it half written.
func WriteFileAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// A temporary file of its own, so two writers never share one.
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp) // no-op once renamed
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

var idEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewID returns a short random lowercase ID.
func NewID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return strings.ToLower(idEncoding.EncodeToString(b))
}

// NewSecret returns 32 random bytes as hex.
func NewSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hashSecret(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
