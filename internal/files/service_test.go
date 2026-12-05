package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newService(t *testing.T) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return NewService(root), dir
}

func TestClean(t *testing.T) {
	for in, want := range map[string]string{"": ".", "/": ".", "/a/b/": "a/b", "/../a": "a", "a/./b/../c": "a/c"} {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSymlinkOutsideRootIsRefused(t *testing.T) {
	s, dir := newService(t)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "secret"), []byte("x"))
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Skip(err)
	}
	if _, _, err := s.Open(context.Background(), "escape/secret"); err == nil {
		t.Fatal("read through a symlink that leaves the root")
	}
	if _, err := s.Save(context.Background(), "escape/new", strings.NewReader("x"), false); err == nil {
		t.Fatal("wrote through a symlink that leaves the root")
	}
	entries, _ := s.List(context.Background(), ".")
	if len(entries) != 0 {
		t.Errorf("listing shows %v, want the escaping link hidden", entries)
	}
}

func TestSaveNoClobberAndTempHidden(t *testing.T) {
	s, _ := newService(t)
	ctx := context.Background()
	if _, err := s.Save(ctx, "d/a.txt", strings.NewReader("1"), true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx, "d/a.txt", strings.NewReader("2"), true); !errors.Is(err, ErrExists) {
		t.Fatalf("second no-clobber save: %v, want ErrExists", err)
	}
	if _, err := s.Save(ctx, "d", strings.NewReader("x"), false); !errors.Is(err, ErrIsDir) {
		t.Fatalf("save over folder: %v", err)
	}
	entries, _ := s.List(ctx, "d")
	if len(entries) != 1 || entries[0].Name != "a.txt" {
		t.Errorf("entries = %+v", entries)
	}
	if err := s.Move(ctx, "d", "d/inner", false); !errors.Is(err, ErrInvalidPath) {
		t.Errorf("move into itself: %v", err)
	}
}

func TestIsText(t *testing.T) {
	s, dir := newService(t)
	write(t, filepath.Join(dir, "t.md"), []byte("xin chào"))
	write(t, filepath.Join(dir, "b.bin"), []byte{0xff, 0, 1})
	if !s.IsText(context.Background(), "t.md", 1<<20) || s.IsText(context.Background(), "b.bin", 1<<20) {
		t.Error("IsText misclassified")
	}
}

func write(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRealFollowsLinksInOrder(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"a/deep", "b", "secret"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// b/up leads to a/deep; b/up/.. is therefore a, not b.
	if err := os.Symlink("../a/deep", filepath.Join(dir, "b", "up")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("up/../../secret", filepath.Join(dir, "b", "tricky")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../..", filepath.Join(dir, "a", "deep", "out")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(root)
	for in, want := range map[string]string{
		"b/up/x":     "a/deep/x",
		"b/up/../y":  "a/y",
		"b/tricky":   "secret",
		"b/new/file": "b/new/file",
		".":          ".",
	} {
		if got, ok := s.Real(in); !ok || got != want {
			t.Errorf("Real(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := s.Real("a/deep/out/x"); ok {
		t.Error("a link out of the root resolved")
	}
}
