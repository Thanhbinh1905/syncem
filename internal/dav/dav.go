// Package dav serves each node's drive over WebDAV at /dav/, so Finder, Windows
// Explorer and Linux file managers can mount it. It applies the same
// permissions and quotas as the web UI.
package dav

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"

	"golang.org/x/net/webdav"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/files"
	"github.com/Thanhbinh1905/syncem/internal/policy"
)

// Prefix is where the drive is mounted.
const Prefix = "/dav"

// Handler serves WebDAV for the signed-in user.
type Handler struct {
	svc   *files.Service
	locks webdav.LockSystem
	log   *slog.Logger
}

// NewHandler wires WebDAV on top of the files service.
func NewHandler(svc *files.Service, log *slog.Logger) *Handler {
	return &Handler{svc: svc, locks: webdav.NewMemLS(), log: log}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFrom(r.Context())
	if p == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	// WebDAV also answers browsers carrying the session cookie: an uploaded HTML
	// or SVG file must not run scripts on this origin.
	w.Header().Set("Content-Security-Policy", "sandbox")
	v := p.View
	v.Real = h.svc.Real
	fs := fsys{svc: h.svc, v: v}
	if r.Method == http.MethodPut {
		// A replacing upload is put in place only once the whole body arrived.
		fs.upload = &body{ReadCloser: r.Body}
		r.Body = fs.upload
	}
	// The WebDAV library answers 405 to a failed write; a declared size over the
	// quota gets the proper 507 before any byte is stored.
	if r.Method == http.MethodPut && r.ContentLength > 0 {
		name := strings.TrimPrefix(r.URL.Path, Prefix)
		if fs.v.CanChange(rel(name)) {
			room, limited, err := fs.room(r.Context(), rel(name), true)
			if err == nil && limited && r.ContentLength > room {
				http.Error(w, "quota exceeded", http.StatusInsufficientStorage)
				return
			}
		}
	}
	// The WebDAV library removes an overwritten destination before moving or
	// copying onto it: refuse a move or copy that cannot succeed first, so the
	// destination survives.
	if r.Method == "MOVE" || r.Method == "COPY" {
		if u, err := url.Parse(r.Header.Get("Destination")); err == nil && strings.HasPrefix(u.Path, Prefix+"/") {
			src, dst := rel(strings.TrimPrefix(r.URL.Path, Prefix)), rel(strings.TrimPrefix(u.Path, Prefix))
			if _, err := fs.Stat(r.Context(), src); err != nil {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			if r.Method == "MOVE" && !fs.v.CanChange(src) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if fs.v.CanChange(dst) && errors.Is(fs.fits(r.Context(), src, dst, r.Method == "COPY"), files.ErrQuota) {
				http.Error(w, "quota exceeded", http.StatusInsufficientStorage)
				return
			}
		}
	}
	dav := &webdav.Handler{
		Prefix:     Prefix,
		FileSystem: fs,
		LockSystem: h.locks,
		Logger: func(r *http.Request, err error) {
			if err != nil && !errors.Is(err, os.ErrNotExist) && !errors.Is(err, os.ErrPermission) {
				h.log.Debug("webdav", "method", r.Method, "path", r.URL.Path, "err", err)
			}
		},
	}
	dav.ServeHTTP(w, r)
}

type fsys struct {
	svc    *files.Service
	v      policy.View
	upload *body // the request body of a PUT
}

// body notes whether a request body was read to its end.
type body struct {
	io.ReadCloser
	done bool
}

func (b *body) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err == io.EOF {
		b.done = true
	}
	return n, err
}

const tempPrefix = ".syncem-upload-"

func rel(name string) string { return files.Clean(name) }

func (f fsys) Mkdir(_ context.Context, name string, perm os.FileMode) error {
	p := rel(name)
	if !f.v.CanChange(p) {
		return f.denied(p)
	}
	defer f.svc.Changed(p)
	return f.svc.Root().Mkdir(p, 0o755)
}

func (f fsys) denied(p string) error {
	if f.v.Navigable(path.Dir(p)) {
		return os.ErrPermission
	}
	return os.ErrNotExist
}

func (f fsys) OpenFile(ctx context.Context, name string, flag int, perm os.FileMode) (webdav.File, error) {
	p := rel(name)
	writing := flag&(os.O_WRONLY|os.O_RDWR|os.O_CREATE|os.O_TRUNC|os.O_APPEND) != 0
	if writing {
		if !f.v.CanChange(p) {
			return nil, f.denied(p)
		}
		unlock := func() {}
		if folder, _, ok := f.v.Quota(p); ok {
			unlock = f.svc.LockQuota(folder)
		}
		file, err := f.openWrite(ctx, p, flag)
		if err != nil {
			unlock()
			return nil, err
		}
		file.unlock = unlock
		return file, nil
	}
	if !f.v.Navigable(p) {
		return nil, os.ErrNotExist
	}
	file, err := f.svc.Root().OpenFile(p, os.O_RDONLY, 0)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !info.IsDir() && !f.v.Can(p, false) {
		file.Close()
		return nil, os.ErrNotExist
	}
	return &davFile{File: file, fs: f, rel: p}, nil
}

// openWrite opens p for writing within its quota.
func (f fsys) openWrite(ctx context.Context, p string, flag int) (*davFile, error) {
	room, limited, err := f.room(ctx, p, flag&os.O_TRUNC != 0)
	if err != nil {
		return nil, err
	}
	if flag&os.O_TRUNC == 0 {
		file, err := f.svc.Root().OpenFile(p, flag, 0o644)
		if err != nil {
			return nil, err
		}
		return &davFile{File: file, fs: f, rel: p, room: room, limited: limited, wrote: true}, nil
	}
	// A replacing write goes to a temporary file, renamed over p on Close, so a
	// failed upload leaves the old file intact.
	if info, err := f.svc.Root().Stat(p); err == nil && info.IsDir() {
		return nil, os.ErrInvalid
	}
	tmp := path.Join(path.Dir(p), tempPrefix+rand.Text())
	file, err := f.svc.Root().OpenFile(tmp, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil, err
	}
	return &davFile{File: file, fs: f, rel: p, tmp: tmp, room: room, limited: limited, wrote: true}, nil
}

// room is how many bytes may still be written to p under its quota.
func (f fsys) room(ctx context.Context, p string, truncate bool) (int64, bool, error) {
	folder, limit, ok := f.v.Quota(p)
	if !ok {
		return 0, false, nil
	}
	used, err := f.svc.Usage(ctx, folder)
	if err != nil {
		return 0, false, err
	}
	room := limit - used
	if truncate {
		if info, err := f.svc.Root().Stat(p); err == nil && !info.IsDir() {
			room += info.Size()
		}
	}
	return room, true, nil
}

func (f fsys) RemoveAll(_ context.Context, name string) error {
	p := rel(name)
	if !f.v.CanChange(p) {
		return f.denied(p)
	}
	defer f.svc.Changed(p)
	return f.svc.Root().RemoveAll(p)
}

func (f fsys) Rename(ctx context.Context, oldName, newName string) error {
	src, dst := rel(oldName), rel(newName)
	if !f.v.CanChange(src) || !f.v.CanChange(dst) {
		return os.ErrPermission
	}
	if folder, _, ok := f.v.Quota(dst); ok && !policy.Within(src, folder) {
		defer f.svc.LockQuota(folder)()
	}
	if err := f.fits(ctx, src, dst, false); err != nil {
		return err
	}
	defer f.svc.Changed(src)
	defer f.svc.Changed(dst)
	return f.svc.Root().Rename(src, dst)
}

// fits reports whether moving (or with copy, copying) src to dst stays within
// dst's quota.
func (f fsys) fits(ctx context.Context, src, dst string, copy bool) error {
	folder, limit, ok := f.v.Quota(dst)
	if !ok || (!copy && policy.Within(src, folder)) {
		return nil
	}
	size, err := f.svc.Usage(ctx, src)
	if err != nil {
		return err
	}
	used, err := f.svc.Usage(ctx, folder)
	if err != nil {
		return err
	}
	if used+size > limit {
		return files.ErrQuota
	}
	return nil
}

func (f fsys) Stat(_ context.Context, name string) (os.FileInfo, error) {
	p := rel(name)
	if !f.v.Navigable(p) {
		return nil, os.ErrNotExist
	}
	info, err := f.svc.Root().Stat(p)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() && !f.v.Can(p, false) {
		return nil, os.ErrNotExist
	}
	return info, nil
}

// davFile hides what the user may not see from directory listings and keeps
// writes within the quota.
type davFile struct {
	*os.File
	fs       fsys
	rel      string
	tmp      string // set while a replacing write goes to a temporary file
	unlock   func() // releases the quota folder after the write
	room     int64
	limited  bool
	wrote    bool
	exceeded bool
	failed   bool
}

func (d *davFile) Write(b []byte) (int, error) {
	if d.limited {
		if int64(len(b)) > d.room {
			d.exceeded = true
			return 0, files.ErrQuota
		}
		d.room -= int64(len(b))
	}
	n, err := d.File.Write(b)
	if err != nil {
		d.failed = true
	}
	return n, err
}

// ReadFrom hides os.File's own, which would write around the quota check.
func (d *davFile) ReadFrom(r io.Reader) (int64, error) {
	return io.Copy(struct{ io.Writer }{d}, r)
}

// Close puts a replacing write in place, or drops a write that failed half way.
func (d *davFile) Close() error {
	err := d.File.Close()
	if !d.wrote {
		return err
	}
	if d.unlock != nil {
		defer d.unlock()
	}
	defer d.fs.svc.Changed(d.rel)
	if d.tmp != "" {
		if err != nil || d.exceeded || d.failed || (d.fs.upload != nil && !d.fs.upload.done) {
			_ = d.fs.svc.Root().Remove(d.tmp)
			return err
		}
		return d.fs.svc.Root().Rename(d.tmp, d.rel)
	}
	if d.exceeded {
		_ = d.fs.svc.Root().Remove(d.rel)
	}
	return err
}

func (d *davFile) Readdir(count int) ([]fs.FileInfo, error) {
	infos, err := d.File.Readdir(count)
	out := infos[:0]
	for _, info := range infos {
		if strings.HasPrefix(info.Name(), tempPrefix) {
			continue
		}
		child := path.Join(d.rel, info.Name())
		if d.rel == "." {
			child = info.Name()
		}
		if d.fs.v.Can(child, false) || (info.IsDir() && d.fs.v.Navigable(child)) {
			out = append(out, info)
		}
	}
	return out, err
}
