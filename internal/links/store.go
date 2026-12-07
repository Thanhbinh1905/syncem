// Package links serves public links: a secret URL that lets anyone without an
// account download one file or folder of this node's drive. The node that
// holds the item keeps the links and their counters.
package links

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/control"
)

var (
	ErrNotFound    = errors.New("link not found")
	ErrInvalid     = errors.New("invalid link settings")
	ErrUnavailable = errors.New("link no longer available")
)

// States of a link. Missing and Revoked-by-permission links stay dead even if
// the item or the permission comes back.
const (
	Active     = "active"
	Expired    = "expired"
	UsedUp     = "used_up"
	Missing    = "missing"   // the item was deleted or moved
	Forbidden  = "forbidden" // the creator lost read access or the grant's link option
	resumeTTL  = 24 * time.Hour
	secretSize = 18 // bytes: 144 bits
)

// PassTTL is how long a correct password opens a link in one browser.
const PassTTL = time.Hour

// Expiry presets a link may be created with.
var presets = map[string]time.Duration{
	"1h":    time.Hour,
	"1d":    24 * time.Hour,
	"7d":    7 * 24 * time.Hour,
	"30d":   30 * 24 * time.Hour,
	"never": 0,
}

// DefaultExpiry is used when a link is created without one.
const DefaultExpiry = "7d"

// Link is one public link. Only a hash of its secret is kept.
type Link struct {
	ID       string `json:"id"`
	Hash     string `json:"hash"`
	UserID   string `json:"user_id"`
	Path     string `json:"path"` // root-relative, as files.Clean returns it
	Dir      bool   `json:"dir"`
	Created  int64  `json:"created"`
	Expires  int64  `json:"expires,omitempty"` // Unix seconds, 0 for never
	Limit    int64  `json:"limit,omitempty"`   // downloads, 0 for no limit
	Used     int64  `json:"used"`
	Password string `json:"password,omitempty"` // argon2id hash
	Dead     string `json:"dead,omitempty"`     // Missing or Forbidden, once seen
}

// Spec is what a user asks for when creating a link.
type Spec struct {
	UserID   string
	Path     string
	Dir      bool
	Expires  string // a preset; "" for DefaultExpiry
	Limit    int64
	Password string
}

type stored struct {
	Key   []byte `json:"key"` // signs password cookies
	Links []Link `json:"links"`
}

// Store keeps the links of this node in <state dir>/links.json.
type Store struct {
	mu      sync.Mutex
	path    string
	now     func() time.Time
	st      stored
	resumes map[string]time.Time // link ID + download key -> until when a Range request resumes it for free
}

// Open loads the links file, creating an empty store when there is none.
func Open(path string, now func() time.Time) (*Store, error) {
	s := &Store{path: path, now: now, resumes: map[string]time.Time{}}
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(b, &s.st); err != nil {
			return nil, fmt.Errorf("parse %s: %w", path, err)
		}
	}
	if len(s.st.Key) == 0 {
		s.st.Key = make([]byte, 32)
		_, _ = rand.Read(s.st.Key)
		if err := s.saveLocked(); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *Store) saveLocked() error {
	b, err := json.MarshalIndent(s.st, "", "  ")
	if err != nil {
		return err
	}
	return control.WriteFileAtomic(s.path, append(b, '\n'))
}

func hashSecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// Create stores a new link and returns its secret, which is shown only once.
func (s *Store) Create(spec Spec) (string, Link, error) {
	if spec.Expires == "" {
		spec.Expires = DefaultExpiry
	}
	ttl, ok := presets[spec.Expires]
	if !ok {
		return "", Link{}, fmt.Errorf("%w: expiry must be 1h, 1d, 7d, 30d or never", ErrInvalid)
	}
	if spec.Limit < 0 {
		return "", Link{}, fmt.Errorf("%w: download limit", ErrInvalid)
	}
	b := make([]byte, secretSize)
	_, _ = rand.Read(b)
	secret := base64.RawURLEncoding.EncodeToString(b)
	now := s.now()
	l := Link{ID: control.NewID(), Hash: hashSecret(secret), UserID: spec.UserID, Path: spec.Path, Dir: spec.Dir,
		Created: now.Unix(), Limit: spec.Limit}
	if ttl > 0 {
		l.Expires = now.Add(ttl).Unix()
	}
	if spec.Password != "" {
		l.Password = control.HashPassword(spec.Password)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.st.Links = append(s.st.Links, l)
	if err := s.saveLocked(); err != nil {
		s.st.Links = s.st.Links[:len(s.st.Links)-1]
		return "", Link{}, err
	}
	return secret, l, nil
}

// Lookup finds a link by its secret.
func (s *Store) Lookup(secret string) (Link, bool) {
	h := hashSecret(secret)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range s.st.Links {
		if hmac.Equal([]byte(l.Hash), []byte(h)) {
			return l, true
		}
	}
	return Link{}, false
}

// Get finds a link by ID.
func (s *Store) Get(id string) (Link, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.indexLocked(id); i >= 0 {
		return s.st.Links[i], true
	}
	return Link{}, false
}

func (s *Store) indexLocked(id string) int {
	return slices.IndexFunc(s.st.Links, func(l Link) bool { return l.ID == id })
}

// List returns the links of one user, or everyone's for "", newest first.
func (s *Store) List(userID string) []Link {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Link{}
	for _, l := range s.st.Links {
		if userID == "" || l.UserID == userID {
			out = append(out, l)
		}
	}
	slices.SortFunc(out, func(a, b Link) int { return int(b.Created - a.Created) })
	return out
}

// Delete revokes a link. With owner set, only that user's link may be revoked.
func (s *Store) Delete(id, owner string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.indexLocked(id)
	if i < 0 || owner != "" && s.st.Links[i].UserID != owner {
		return ErrNotFound
	}
	s.st.Links = slices.Delete(s.st.Links, i, i+1)
	return s.saveLocked()
}

// State tells whether a link still serves, and if not, why.
func (s *Store) State(l Link) string {
	switch {
	case l.Dead != "":
		return l.Dead
	case l.Expires != 0 && s.now().Unix() >= l.Expires:
		return Expired
	case l.Limit > 0 && l.Used >= l.Limit:
		return UsedUp
	}
	return Active
}

// Sweep asks check about every live link and marks dead for good those it
// names a reason for (Missing or Forbidden).
func (s *Store) Sweep(check func(Link) string) {
	s.mu.Lock()
	links := slices.Clone(s.st.Links)
	s.mu.Unlock()
	dead := map[string]string{}
	for _, l := range links {
		if l.Dead == "" {
			if why := check(l); why != "" {
				dead[l.ID] = why
			}
		}
	}
	if len(dead) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.st.Links {
		if why, ok := dead[s.st.Links[i].ID]; ok && s.st.Links[i].Dead == "" {
			s.st.Links[i].Dead = why
		}
	}
	_ = s.saveLocked()
}

// Count records one download of a link. key names the download: the client
// and the file. A Range request for a download already counted within a day is
// its resume and does not count again, even once the limit is reached.
func (s *Store) Count(id, key string, ranged bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.indexLocked(id)
	if i < 0 {
		return ErrUnavailable
	}
	l := &s.st.Links[i]
	now := s.now()
	for k, until := range s.resumes {
		if !now.Before(until) {
			delete(s.resumes, k)
		}
	}
	rk := id + "\x00" + key
	if _, ok := s.resumes[rk]; ok && ranged && l.Dead == "" && (l.Expires == 0 || now.Unix() < l.Expires) {
		return nil
	}
	if s.State(*l) != Active {
		return ErrUnavailable
	}
	l.Used++
	if err := s.saveLocked(); err != nil {
		l.Used--
		return err
	}
	s.resumes[rk] = now.Add(resumeTTL)
	return nil
}

// PassCookie is the value of the cookie that proves a browser gave the link's password.
func (s *Store) PassCookie(l Link) string {
	exp := strconv.FormatInt(s.now().Add(PassTTL).Unix(), 10)
	return exp + "." + s.mac(l, exp)
}

// CheckPassCookie verifies a cookie made by PassCookie for the same link.
func (s *Store) CheckPassCookie(l Link, v string) bool {
	exp, mac, ok := strings.Cut(v, ".")
	n, err := strconv.ParseInt(exp, 10, 64)
	if !ok || err != nil || s.now().Unix() >= n {
		return false
	}
	return hmac.Equal([]byte(mac), []byte(s.mac(l, exp)))
}

func (s *Store) mac(l Link, exp string) string {
	m := hmac.New(sha256.New, s.st.Key)
	m.Write([]byte(l.ID + "\x00" + l.Password + "\x00" + exp))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
