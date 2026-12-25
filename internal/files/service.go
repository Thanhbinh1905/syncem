// Package files is the shared folder: listing, search, upload, download, rename,
// delete and zip, all confined to one root directory.
package files

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrNotFound    = errors.New("not found")
	ErrExists      = errors.New("already exists")
	ErrInvalidPath = errors.New("invalid path")
	ErrIsDir       = errors.New("is a directory")
	ErrMethod      = errors.New("method not allowed")
	ErrForbidden   = errors.New("you do not have permission for this")
	ErrOtherUser   = errors.New("another user is signed in")
)

// tempPrefix marks in-progress uploads; listings hide them.
const tempPrefix = ".syncem-upload-"

// Entry is one file or directory. For a directory, Size is its number of children.
type Entry struct {
	Name    string
	Dir     bool
	Symlink bool
	Size    int64
	ModTime time.Time
}

// Service operates on the shared folder through os.Root, so no path can escape it.
type Service struct {
	root  *os.Root
	usage usage
}

// NewService takes the opened shared folder.
func NewService(root *os.Root) *Service { return &Service{root: root} }

// Root is the shared folder, for other protocols such as WebDAV.
func (s *Service) Root() *os.Root { return s.root }

// Changed tells the service that rel was written by another protocol.
func (s *Service) Changed(rel string) { s.changed(rel) }

// Clean turns a slash-separated URL path into a root-relative path; the root is ".".
func Clean(p string) string {
	c := strings.TrimPrefix(path.Clean("/"+p), "/")
	if c == "" {
		return "."
	}
	return c
}

// Stat describes one path.
func (s *Service) Stat(_ context.Context, rel string) (Entry, error) {
	info, err := s.root.Stat(rel)
	if err != nil {
		return Entry{}, wrap(err)
	}
	return s.entry(rel, path.Base(rel), info, false), nil
}

// List returns the children of a directory.
func (s *Service) List(_ context.Context, rel string) ([]Entry, error) {
	f, err := s.root.Open(rel)
	if err != nil {
		return nil, wrap(err)
	}
	defer f.Close()
	des, err := f.ReadDir(-1)
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]Entry, 0, len(des))
	for _, de := range des {
		if strings.HasPrefix(de.Name(), tempPrefix) {
			continue
		}
		child := path.Join(rel, de.Name())
		symlink := de.Type()&fs.ModeSymlink != 0
		info, err := s.root.Stat(child) // follows symlinks that stay inside the root
		if err != nil {
			continue
		}
		out = append(out, s.entry(child, de.Name(), info, symlink))
	}
	return out, nil
}

// Search walks a directory for names containing q, case-insensitively.
// Entry names are paths relative to rel.
func (s *Service) Search(ctx context.Context, rel, q string, limit int) ([]Entry, error) {
	q = strings.ToLower(q)
	var out []Entry
	err := fs.WalkDir(s.root.FS(), rel, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if p == rel || strings.HasPrefix(d.Name(), tempPrefix) {
			return nil
		}
		if !strings.Contains(strings.ToLower(d.Name()), q) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		name := strings.TrimPrefix(p, rel+"/")
		if rel == "." {
			name = p
		}
		out = append(out, s.entry(p, name, info, d.Type()&fs.ModeSymlink != 0))
		if len(out) >= limit {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, wrap(err)
	}
	return out, nil
}

// Open opens a regular file for reading.
func (s *Service) Open(_ context.Context, rel string) (*os.File, fs.FileInfo, error) {
	f, err := s.root.Open(rel)
	if err != nil {
		return nil, nil, wrap(err)
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, wrap(err)
	}
	if info.IsDir() {
		f.Close()
		return nil, nil, ErrIsDir
	}
	return f, info, nil
}

// Save writes r to rel atomically, creating parent folders. With noClobber it
// fails with ErrExists instead of replacing an existing file.
func (s *Service) Save(_ context.Context, rel string, r io.Reader, noClobber bool) (int64, error) {
	if rel == "." {
		return 0, ErrInvalidPath
	}
	if info, err := s.root.Stat(rel); err == nil {
		if info.IsDir() {
			return 0, ErrIsDir
		}
		if noClobber {
			return 0, ErrExists
		}
	}
	dir := path.Dir(rel)
	if err := s.root.MkdirAll(dir, 0o755); err != nil {
		return 0, wrap(err)
	}
	tmp := path.Join(dir, tempPrefix+randomHex())
	f, err := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, wrap(err)
	}
	defer s.root.Remove(tmp) // no-op once renamed
	defer s.changed(rel)
	n, err := io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return n, fmt.Errorf("write %s: %w", rel, err)
	}
	if noClobber {
		// Link fails if rel appeared meanwhile, so a concurrent upload is never overwritten.
		if err := s.root.Link(tmp, rel); err != nil {
			return n, wrap(err)
		}
		return n, nil
	}
	return n, wrap(s.root.Rename(tmp, rel))
}

// Real resolves the symlinks in rel the way the filesystem does, one component
// at a time, so ".." after a link climbs from where the link led. The part of
// rel that does not exist yet is kept as given. ok is false for a link that
// leaves the root or loops.
func (s *Service) Real(rel string) (string, bool) {
	if rel == "." {
		return rel, true
	}
	todo := strings.Split(rel, "/")
	cur := "."
	for hops := 0; len(todo) > 0; {
		part := todo[0]
		todo = todo[1:]
		switch part {
		case "", ".":
			continue
		case "..":
			if cur == "." {
				return "", false
			}
			cur = path.Dir(cur)
			continue
		}
		next := path.Join(cur, part)
		info, err := s.root.Lstat(next)
		if err != nil {
			return path.Join(append([]string{next}, todo...)...), errors.Is(err, fs.ErrNotExist)
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			cur = next
			continue
		}
		target, err := s.root.Readlink(next)
		if hops++; err != nil || path.IsAbs(target) || hops > 40 {
			return "", false
		}
		todo = append(strings.Split(target, "/"), todo...)
	}
	return cur, true
}

// Remove deletes a file or a directory tree.
func (s *Service) Remove(_ context.Context, rel string) error {
	if rel == "." {
		return ErrInvalidPath
	}
	if _, err := s.root.Lstat(rel); err != nil {
		return wrap(err)
	}
	defer s.changed(rel)
	return wrap(s.root.RemoveAll(rel))
}

// Move renames src to dst, creating dst's parent folders.
func (s *Service) Move(_ context.Context, src, dst string, overwrite bool) error {
	if src == "." || dst == "." || dst == src || strings.HasPrefix(dst, src+"/") {
		return ErrInvalidPath
	}
	if _, err := s.root.Lstat(src); err != nil {
		return wrap(err)
	}
	if _, err := s.root.Lstat(dst); err == nil {
		if !overwrite {
			return ErrExists
		}
		if err := s.root.RemoveAll(dst); err != nil {
			return wrap(err)
		}
	}
	if err := s.root.MkdirAll(path.Dir(dst), 0o755); err != nil {
		return wrap(err)
	}
	defer s.changed(src)
	defer s.changed(dst)
	return wrap(s.root.Rename(src, dst))
}

// Mkdir creates a directory and its parents.
func (s *Service) Mkdir(_ context.Context, rel string) error {
	if _, err := s.root.Lstat(rel); err == nil {
		return ErrExists
	}
	return wrap(s.root.MkdirAll(rel, 0o755))
}

// IsText reports whether a small file looks like UTF-8 text, so the browser may edit it.
func (s *Service) IsText(_ context.Context, rel string, maxSize int64) bool {
	f, err := s.root.Open(rel)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.IsDir() || info.Size() > maxSize {
		return false
	}
	buf := make([]byte, 8192)
	n, _ := io.ReadFull(f, buf)
	truncated := n == len(buf)
	buf = buf[:n]
	if bytes.IndexByte(buf, 0) >= 0 {
		return false
	}
	// A full sample may end in the middle of a multi-byte rune.
	for i := 0; truncated && i < utf8.UTFMax-1 && !utf8.Valid(buf); i++ {
		buf = buf[:len(buf)-1]
	}
	return utf8.Valid(buf)
}

func (s *Service) entry(rel, name string, info fs.FileInfo, symlink bool) Entry {
	e := Entry{Name: name, Dir: info.IsDir(), Symlink: symlink, Size: info.Size(), ModTime: info.ModTime()}
	if e.Dir {
		e.Size = 0
		if f, err := s.root.Open(rel); err == nil {
			names, _ := f.Readdirnames(-1)
			f.Close()
			e.Size = int64(len(names))
		}
	}
	return e
}

func wrap(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: %w", ErrNotFound, err)
	case errors.Is(err, fs.ErrExist):
		return fmt.Errorf("%w: %w", ErrExists, err)
	case strings.Contains(err.Error(), "path escapes from parent"):
		return fmt.Errorf("%w: %w", ErrInvalidPath, err)
	}
	return err
}

func randomHex() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
