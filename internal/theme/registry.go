package theme

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Prefix is the URL path theme files are served under, by content hash.
const Prefix = "/__syncem/themes/"

// DefaultID is the theme of accounts that chose none.
const DefaultID = "notebook"

// LocalID names the theme a node loads from a folder on disk, for its author.
const LocalID = "local"

// AssetCSP keeps a theme file inert when opened on its own: an SVG cannot run
// a script or load anything.
const AssetCSP = "default-src 'none'; style-src 'unsafe-inline'; sandbox"

var hashPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Theme is a theme a node can serve.
type Theme struct {
	ID      string
	Builtin bool
	*Bundle
	css []byte
}

// URL is where the theme's file is served.
func (t *Theme) URL(file string) string { return Prefix + t.Hash + "/" + file }

// Builtin is a theme shipped inside syncem.
type Builtin struct {
	ID     string
	Bundle *Bundle
}

// Ref names an installed theme by ID and content hash, as the control lists it.
type Ref struct {
	ID   string `json:"id"`
	Hash string `json:"hash"`
}

// Registry holds the built-in themes and the installed ones, which are kept as
// <dir>/<hash>.tar.gz.
type Registry struct {
	dir      string
	builtins []*Theme

	syncMu    sync.Mutex
	mu        sync.RWMutex
	installed map[string]*Theme // by ID

	localMu sync.Mutex
	local   *localTheme
}

type localTheme struct {
	dir    string
	stamp  string
	theme  *Theme
	broken func(error)
}

// NewRegistry opens the store folder. The first built-in is the fallback when
// DefaultID is not among them.
func NewRegistry(dir string, builtins []Builtin) (*Registry, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	r := &Registry{dir: dir, installed: map[string]*Theme{}}
	for _, b := range builtins {
		r.builtins = append(r.builtins, newTheme(b.ID, true, b.Bundle))
	}
	return r, nil
}

func newTheme(id string, builtin bool, b *Bundle) *Theme {
	return &Theme{ID: id, Builtin: builtin, Bundle: b, css: b.Stylesheet()}
}

// AddLocal serves the theme in dir as LocalID. Each lookup reloads it when a
// file changed; an edit that breaks it goes to broken, and the last good
// version stays.
func (r *Registry) AddLocal(dir string, broken func(error)) error {
	b, stamp, err := loadDir(dir)
	if err != nil {
		return err
	}
	if broken == nil {
		broken = func(error) {}
	}
	r.localMu.Lock()
	r.local = &localTheme{dir: dir, stamp: stamp, theme: newTheme(LocalID, false, b), broken: broken}
	r.localMu.Unlock()
	return nil
}

func (r *Registry) localTheme() *Theme {
	r.localMu.Lock()
	defer r.localMu.Unlock()
	l := r.local
	if l == nil {
		return nil
	}
	if stamp := dirStamp(l.dir); stamp != l.stamp {
		l.stamp = stamp
		b, _, err := loadDir(l.dir)
		if err != nil {
			l.broken(err)
		} else {
			l.theme = newTheme(LocalID, false, b)
		}
	}
	return l.theme
}

func loadDir(dir string) (*Bundle, string, error) {
	stamp := dirStamp(dir)
	b, err := LoadFS(os.DirFS(dir))
	return b, stamp, err
}

// dirStamp changes whenever a file in dir is added, removed or written.
func dirStamp(dir string) string {
	var sb strings.Builder
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			fmt.Fprintf(&sb, "%s %d %d\n", p, info.Size(), info.ModTime().UnixNano())
		}
		return nil
	})
	return sb.String()
}

// Get finds a theme by ID, or nil.
func (r *Registry) Get(id string) *Theme {
	if id == LocalID {
		return r.localTheme()
	}
	for _, t := range r.builtins {
		if t.ID == id {
			return t
		}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.installed[id]
}

// Resolve is Get with the default theme in place of a missing one.
func (r *Registry) Resolve(id string) *Theme {
	if t := r.Get(id); t != nil {
		return t
	}
	if t := r.Get(DefaultID); t != nil {
		return t
	}
	return r.builtins[0]
}

// List returns the built-in themes, then the installed ones by name.
func (r *Registry) List() []*Theme {
	r.mu.RLock()
	inst := make([]*Theme, 0, len(r.installed))
	for _, t := range r.installed {
		inst = append(inst, t)
	}
	r.mu.RUnlock()
	slices.SortFunc(inst, func(a, b *Theme) int {
		return strings.Compare(strings.ToLower(a.Manifest.Name), strings.ToLower(b.Manifest.Name))
	})
	out := append(slices.Clone(r.builtins), inst...)
	if l := r.localTheme(); l != nil {
		out = append(out, l)
	}
	return out
}

func (r *Registry) file(hash string) string { return filepath.Join(r.dir, hash+".tar.gz") }

// Store keeps a checked bundle on disk, ready for Sync to load.
func (r *Registry) Store(b *Bundle) error {
	var buf bytes.Buffer
	if err := b.WriteArchive(&buf); err != nil {
		return err
	}
	return writeFileAtomic(r.file(b.Hash), buf.Bytes())
}

// Sync makes the installed themes match list. A theme missing from disk comes
// from fetch, when given; every theme is checked again, and must match its hash.
func (r *Registry) Sync(list []Ref, fetch func(hash string) (io.ReadCloser, error)) error {
	r.syncMu.Lock()
	defer r.syncMu.Unlock()
	next := map[string]*Theme{}
	var errs []error
	for _, ref := range list {
		if !hashPattern.MatchString(ref.Hash) {
			errs = append(errs, fmt.Errorf("theme %s: bad hash", ref.ID))
			continue
		}
		if cur := r.Get(ref.ID); cur != nil && !cur.Builtin && cur.Hash == ref.Hash {
			next[ref.ID] = cur
			continue
		}
		t, err := r.load(ref, fetch)
		if err != nil {
			errs = append(errs, fmt.Errorf("theme %s: %w", ref.ID, err))
			continue
		}
		next[ref.ID] = t
	}
	r.mu.Lock()
	r.installed = next
	r.mu.Unlock()
	r.prune(list)
	return errors.Join(errs...)
}

func (r *Registry) load(ref Ref, fetch func(string) (io.ReadCloser, error)) (*Theme, error) {
	data, err := os.ReadFile(r.file(ref.Hash))
	fetched := false
	if errors.Is(err, os.ErrNotExist) && fetch != nil {
		rc, ferr := fetch(ref.Hash)
		if ferr != nil {
			return nil, ferr
		}
		data, err = io.ReadAll(io.LimitReader(rc, MaxArchiveSize+1))
		rc.Close()
		fetched = true
	}
	if err != nil {
		return nil, err
	}
	files, err := ReadArchive(bytes.NewReader(data), false)
	if err != nil {
		return nil, err
	}
	b, err := NewBundle(files)
	if err != nil {
		return nil, err
	}
	if b.Hash != ref.Hash {
		return nil, fmt.Errorf("content does not match hash %s", ref.Hash)
	}
	if fetched {
		if err := writeFileAtomic(r.file(ref.Hash), data); err != nil {
			return nil, err
		}
	}
	return newTheme(ref.ID, false, b), nil
}

// prune deletes stored themes no longer listed.
func (r *Registry) prune(list []Ref) {
	entries, err := os.ReadDir(r.dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		hash, ok := strings.CutSuffix(e.Name(), ".tar.gz")
		if !ok || slices.ContainsFunc(list, func(ref Ref) bool { return ref.Hash == hash }) {
			continue
		}
		_ = os.Remove(filepath.Join(r.dir, e.Name()))
	}
}

// Archive opens a stored theme by hash, for another node to fetch.
func (r *Registry) Archive(hash string) ([]byte, error) {
	if !hashPattern.MatchString(hash) {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(r.file(hash))
}

func (r *Registry) byHash(hash string) *Theme {
	for _, t := range r.List() {
		if t.Hash == hash {
			return t
		}
	}
	return nil
}

// Handler serves Prefix<hash>/<file>. Content never changes under a hash, so
// browsers may cache it for good.
func (r *Registry) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		hash, file, _ := strings.Cut(strings.TrimPrefix(req.URL.Path, Prefix), "/")
		t := r.byHash(hash)
		if t == nil || file == ManifestFile || path.Clean(file) != file {
			http.NotFound(w, req)
			return
		}
		body, ok := t.Files[file]
		if file == StylesheetFile {
			body = t.css
		}
		if !ok {
			http.NotFound(w, req)
			return
		}
		h := w.Header()
		ctype := mime.TypeByExtension(path.Ext(file))
		if path.Ext(file) == ".woff2" {
			ctype = "font/woff2"
		}
		h.Set("Content-Type", ctype)
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
		h.Set("Content-Security-Policy", AssetCSP)
		h.Set("X-Content-Type-Options", "nosniff")
		http.ServeContent(w, req, "", time.Time{}, bytes.NewReader(body))
	})
}

func writeFileAtomic(name string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(name), filepath.Base(name)+".*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), name)
}
