package theme

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func bundleOf(t *testing.T, name string) *Bundle {
	t.Helper()
	files := validFiles()
	files["theme.json"] = []byte(`{"schema": 1, "name": "` + name + `", "icons": {"dir": "icons/dir.svg"}}`)
	b, err := NewBundle(files)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func newRegistry(t *testing.T) (*Registry, string) {
	t.Helper()
	dir := t.TempDir()
	r, err := NewRegistry(dir, []Builtin{{ID: "notebook", Bundle: bundleOf(t, "Notebook")}, {ID: "arcade", Bundle: bundleOf(t, "Arcade")}})
	if err != nil {
		t.Fatal(err)
	}
	return r, dir
}

func TestRegistryResolvesBuiltinsAndDefault(t *testing.T) {
	r, _ := newRegistry(t)
	if got := r.Resolve("arcade"); got.ID != "arcade" || !got.Builtin {
		t.Fatalf("Resolve(arcade) = %+v", got)
	}
	if got := r.Resolve("nobody/nothing"); got.ID != DefaultID {
		t.Fatalf("Resolve(unknown) = %s, want %s", got.ID, DefaultID)
	}
	if r.Get("nobody/nothing") != nil {
		t.Fatal("Get(unknown) found a theme")
	}
}

func TestRegistryStoreAndSync(t *testing.T) {
	r, dir := newRegistry(t)
	b := bundleOf(t, "Mine")
	if err := r.Store(b); err != nil {
		t.Fatal(err)
	}
	if err := r.Sync([]Ref{{ID: "me/mine", Hash: b.Hash}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := r.Get("me/mine"); got == nil || got.Manifest.Name != "Mine" || got.Builtin {
		t.Fatalf("Get(me/mine) = %+v", got)
	}
	if n := len(r.List()); n != 3 {
		t.Fatalf("List has %d themes, want 3", n)
	}

	// A fresh registry on the same folder loads the theme from disk.
	again, err := NewRegistry(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := again.Sync([]Ref{{ID: "me/mine", Hash: b.Hash}}, nil); err != nil || again.Get("me/mine") == nil {
		t.Fatalf("reload: %v", err)
	}

	// Dropped from the list: gone from memory and disk.
	if err := r.Sync(nil, nil); err != nil {
		t.Fatal(err)
	}
	if r.Get("me/mine") != nil {
		t.Fatal("removed theme still listed")
	}
	if _, err := os.Stat(filepath.Join(dir, b.Hash+".tar.gz")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed theme still on disk: %v", err)
	}
}

func TestRegistrySyncFetchesMissingThemes(t *testing.T) {
	r, _ := newRegistry(t)
	b := bundleOf(t, "Remote")
	var archive bytes.Buffer
	if err := b.WriteArchive(&archive); err != nil {
		t.Fatal(err)
	}
	fetch := func(hash string) (io.ReadCloser, error) {
		if hash != b.Hash {
			t.Fatalf("fetched %s", hash)
		}
		return io.NopCloser(bytes.NewReader(archive.Bytes())), nil
	}
	if err := r.Sync([]Ref{{ID: "far/remote", Hash: b.Hash}}, fetch); err != nil {
		t.Fatal(err)
	}
	if r.Get("far/remote") == nil {
		t.Fatal("fetched theme not loaded")
	}
}

func TestRegistrySyncRefusesTamperedThemes(t *testing.T) {
	r, _ := newRegistry(t)
	files := validFiles()
	files["x.js"] = []byte("alert(1)")
	var archive bytes.Buffer
	if err := (&Bundle{Files: files}).WriteArchive(&archive); err != nil {
		t.Fatal(err)
	}
	fetch := func(string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(archive.Bytes())), nil }
	if err := r.Sync([]Ref{{ID: "evil/theme", Hash: "0123456789abcdef"}}, fetch); err == nil {
		t.Fatal("a theme with a script was loaded")
	}
	if r.Get("evil/theme") != nil {
		t.Fatal("tampered theme listed")
	}

	good := bundleOf(t, "Other")
	archive.Reset()
	if err := good.WriteArchive(&archive); err != nil {
		t.Fatal(err)
	}
	if err := r.Sync([]Ref{{ID: "evil/theme", Hash: "0123456789abcdef"}}, fetch); err == nil || r.Get("evil/theme") != nil {
		t.Fatal("a theme whose content does not match its hash was loaded")
	}
}

func TestRegistryServesThemeFiles(t *testing.T) {
	r, _ := newRegistry(t)
	th := r.Resolve("notebook")
	h := r.Handler()
	get := func(p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, p, nil))
		return w
	}

	w := get(th.URL("theme.css"))
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/css") || !strings.Contains(w.Body.String(), `[data-icon="dir"]`) {
		t.Fatalf("theme.css: %d %q %q", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}
	if cc := w.Header().Get("Cache-Control"); !strings.Contains(cc, "immutable") {
		t.Fatalf("Cache-Control = %q", cc)
	}
	w = get(th.URL("icons/dir.svg"))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "image/svg+xml" {
		t.Fatalf("svg: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if csp := w.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "sandbox") || !strings.Contains(csp, "default-src 'none'") {
		t.Fatalf("svg CSP = %q", csp)
	}
	if w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("no nosniff")
	}
	for _, p := range []string{th.URL("missing.png"), th.URL("../" + th.Hash + "/theme.css"), Prefix + "0000000000000000/theme.css", th.URL("README.md")} {
		if w := get(p); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", p, w.Code)
		}
	}
}

func TestRegistryLocalThemeFollowsItsFolder(t *testing.T) {
	r, _ := newRegistry(t)
	dir := t.TempDir()
	for name, body := range validFiles() {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write := func(css string) {
		later := time.Now().Add(time.Minute)
		if err := errors.Join(os.WriteFile(filepath.Join(dir, "theme.css"), []byte(css), 0o644), os.Chtimes(filepath.Join(dir, "theme.css"), later, later)); err != nil {
			t.Fatal(err)
		}
	}
	write(`body { color: red; }`)
	var broken []error
	if err := r.AddLocal(dir, func(err error) { broken = append(broken, err) }); err != nil {
		t.Fatal(err)
	}
	first := r.Get(LocalID)
	if first == nil || !strings.Contains(string(first.css), "red") || r.List()[len(r.List())-1].ID != LocalID {
		t.Fatalf("local theme not listed: %+v", first)
	}

	write(`body { color: blue; }`)
	if got := r.Get(LocalID); got.Hash == first.Hash || !strings.Contains(string(got.css), "blue") {
		t.Fatalf("edit not picked up: %s", got.css)
	}

	write(`@import url(theme.css);`)
	if got := r.Get(LocalID); !strings.Contains(string(got.css), "blue") || len(broken) != 1 {
		t.Fatalf("broken edit replaced the theme or was not reported: %v", broken)
	}
	r.Get(LocalID)
	if len(broken) != 1 {
		t.Fatalf("the same broken edit was reported again: %v", broken)
	}

	bad := t.TempDir()
	if err := r.AddLocal(bad, nil); err == nil {
		t.Fatal("an empty folder was accepted")
	}
}
