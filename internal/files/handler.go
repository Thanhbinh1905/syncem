package files

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/web"
)

const (
	searchLimit = 1000
	editMaxSize = 4 << 20
)

// Handler serves the shared folder over HTTP. It speaks the subset of WebDAV the
// UI and the CLI use: GET/HEAD, PUT, DELETE, MKCOL and MOVE with a Destination
// header. Every request is checked against the signed-in user's view.
type Handler struct {
	svc   *Service
	pages *web.Pages
	log   *slog.Logger
	node  func() NodeInfo
}

// NodeInfo tells the UI which node it is on.
type NodeInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Control bool   `json:"control"`
}

// NewHandler wires the file endpoints.
func NewHandler(svc *Service, pages *web.Pages, log *slog.Logger, node func() NodeInfo) *Handler {
	return &Handler{svc: svc, pages: pages, log: log, node: node}
}

// pathItem and indexData are the JSON contract with web/ui/index.js and the CLI.
type pathItem struct {
	PathType string `json:"path_type"` // Dir, SymlinkDir, File, SymlinkFile
	Name     string `json:"name"`
	MTime    int64  `json:"mtime"`          // Unix milliseconds
	Size     int64  `json:"size"`           // bytes, or number of children for a directory
	Link     bool   `json:"link,omitempty"` // the user may create a public link to it
}

type indexData struct {
	Href         string     `json:"href"`
	Kind         string     `json:"kind"` // Index, Edit, View
	URIPrefix    string     `json:"uri_prefix"`
	AllowUpload  bool       `json:"allow_upload"`
	AllowDelete  bool       `json:"allow_delete"`
	AllowSearch  bool       `json:"allow_search"`
	AllowArchive bool       `json:"allow_archive"`
	DirExists    bool       `json:"dir_exists"`
	User         string     `json:"user"`
	Admin        bool       `json:"admin"`
	Node         NodeInfo   `json:"node"`
	Paths        []pathItem `json:"paths"`
	Editable     bool       `json:"editable"`
	Elsewhere    bool       `json:"elsewhere"` // nothing here for this user: the page offers their other machines
}

func (h *Handler) view(r *http.Request) policy.View {
	if p := auth.PrincipalFrom(r.Context()); p != nil {
		v := p.View
		v.Real = h.svc.Real
		return v
	}
	return policy.View{}
}

// Serve dispatches on the method.
func (h *Handler) Serve(w http.ResponseWriter, r *http.Request) error {
	rel := Clean(r.URL.Path)
	v := h.view(r)
	user := ""
	if p := auth.PrincipalFrom(r.Context()); p != nil {
		user = p.User.Name
	}
	// The cookie follows the last sign-in in the browser. A page opened before
	// that names its own user, so its uploads are not stored as someone else's.
	if want := r.Header.Get("X-Syncem-User"); want != "" && want != user {
		return ErrOtherUser
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		return h.get(w, r, rel)
	case http.MethodPut:
		if strings.HasSuffix(r.URL.Path, "/") {
			return ErrInvalidPath
		}
		if err := allowChange(v, rel); err != nil {
			return err
		}
		if folder, _, ok := v.Quota(rel); ok {
			defer h.svc.LockQuota(folder)()
		}
		body, err := h.withinQuota(r.Context(), v, rel, r.Body, -1)
		if err != nil {
			return err
		}
		noClobber := r.Header.Get("If-None-Match") == "*"
		n, err := h.svc.Save(r.Context(), rel, body, noClobber)
		if err != nil {
			return err
		}
		h.log.Info("upload", "user", user, "path", rel, "bytes", n)
		w.WriteHeader(http.StatusCreated)
	case http.MethodDelete:
		if err := allowChange(v, rel); err != nil {
			return err
		}
		if err := h.svc.Remove(r.Context(), rel); err != nil {
			return err
		}
		h.log.Info("delete", "user", user, "path", rel)
		w.WriteHeader(http.StatusNoContent)
	case "MKCOL":
		if err := allowChange(v, rel); err != nil {
			return err
		}
		if err := h.svc.Mkdir(r.Context(), rel); err != nil {
			return err
		}
		w.WriteHeader(http.StatusCreated)
	case "MOVE":
		u, err := url.Parse(r.Header.Get("Destination"))
		if err != nil || u.Path == "" {
			return ErrInvalidPath
		}
		dst := Clean(u.Path)
		if err := allowChange(v, rel); err != nil {
			return err
		}
		if err := allowChange(v, dst); err != nil {
			return err
		}
		if folder, _, ok := v.Quota(dst); ok {
			defer h.svc.LockQuota(folder)()
		}
		if err := h.moveWithinQuota(r.Context(), v, rel, dst); err != nil {
			return err
		}
		if err := h.svc.Move(r.Context(), rel, dst, r.Header.Get("Overwrite") != "F"); err != nil {
			return err
		}
		h.log.Info("move", "user", user, "from", rel, "to", dst)
		w.WriteHeader(http.StatusCreated)
	default:
		return ErrMethod
	}
	return nil
}

// allowChange hides what the user cannot see and forbids what they can see but not change.
func allowChange(v policy.View, rel string) error {
	if v.CanChange(rel) {
		return nil
	}
	if v.Navigable(rel) || v.Navigable(path.Dir(rel)) {
		return ErrForbidden
	}
	return ErrNotFound
}

// withinQuota limits body to the room left in the quota covering rel. replaced
// is the size of the file being overwritten, or -1 to look it up.
func (h *Handler) withinQuota(ctx context.Context, v policy.View, rel string, body io.Reader, replaced int64) (io.Reader, error) {
	folder, limit, ok := v.Quota(rel)
	if !ok {
		return body, nil
	}
	used, err := h.svc.Usage(ctx, folder)
	if err != nil {
		return nil, err
	}
	if replaced < 0 {
		replaced = 0
		if e, err := h.svc.Stat(ctx, rel); err == nil && !e.Dir {
			replaced = e.Size
		}
	}
	room := limit - used + replaced
	if room <= 0 {
		return nil, ErrQuota
	}
	return LimitQuota(body, room), nil
}

// moveWithinQuota refuses a move that brings more data under a full quota.
func (h *Handler) moveWithinQuota(ctx context.Context, v policy.View, src, dst string) error {
	folder, limit, ok := v.Quota(dst)
	if !ok || policy.Within(src, folder) {
		return nil
	}
	size, err := h.svc.Usage(ctx, src)
	if err != nil {
		return err
	}
	used, err := h.svc.Usage(ctx, folder)
	if err != nil {
		return err
	}
	if used+size > limit {
		return ErrQuota
	}
	return nil
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request, rel string) error {
	q := r.URL.Query()
	v := h.view(r)
	if !v.Navigable(rel) {
		if rel == "." && !q.Has("json") {
			data := h.data(r, rel, "Index")
			data.Elsewhere, data.Paths = true, []pathItem{}
			return h.pages.Index(w, r, http.StatusOK, data)
		}
		return ErrNotFound
	}
	e, err := h.svc.Stat(r.Context(), rel)
	if errors.Is(err, ErrNotFound) && strings.HasSuffix(r.URL.Path, "/") && v.Can(rel, true) {
		// A folder that does not exist yet: show it empty, an upload will create it.
		return h.index(w, r, rel, nil, false)
	}
	if err != nil {
		return err
	}
	if e.Dir {
		if !strings.HasSuffix(r.URL.Path, "/") {
			target := r.URL.EscapedPath() + "/"
			if r.URL.RawQuery != "" {
				target += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, target, http.StatusMovedPermanently)
			return nil
		}
		if q.Has("zip") {
			if !v.Can(rel, false) {
				return ErrForbidden
			}
			return h.zip(w, r, rel)
		}
		var entries []Entry
		if term := strings.TrimSpace(q.Get("q")); term != "" {
			entries, err = h.svc.Search(r.Context(), rel, term, searchLimit)
		} else {
			entries, err = h.svc.List(r.Context(), rel)
		}
		if err != nil {
			return err
		}
		return h.index(w, r, rel, h.visible(r, v, rel, entries), true)
	}
	if !v.Can(rel, false) {
		return ErrNotFound
	}
	if q.Has("edit") || q.Has("view") {
		kind := "View"
		if q.Has("edit") {
			kind = "Edit"
		}
		data := h.data(r, rel, kind)
		data.Editable = v.CanChange(rel) && h.svc.IsText(r.Context(), rel, editMaxSize)
		return h.pages.Index(w, r, http.StatusOK, data)
	}
	if IsHTML(rel) && q.Has("frame") {
		return h.frame(w, r, rel)
	}
	return h.file(w, r, rel)
}

// frame sends an HTML file to the frame of the file viewer.
func (h *Handler) frame(w http.ResponseWriter, r *http.Request, rel string) error {
	f, _, err := h.svc.Open(r.Context(), rel)
	if err != nil {
		return err
	}
	defer f.Close()
	return ServeHTML(w, r, f, h.pages.AssetURL("share-frame.js"))
}

// visible keeps the entries the user may see. A folder they can only pass
// through counts only the children they may see.
func (h *Handler) visible(r *http.Request, v policy.View, dir string, entries []Entry) []Entry {
	readable := v.Can(dir, false)
	out := entries[:0]
	for _, e := range entries {
		full := e.Name
		if dir != "." {
			full = dir + "/" + e.Name
		}
		switch {
		case readable && !e.Symlink, v.Can(full, false):
			out = append(out, e)
		case e.Dir && v.Navigable(full):
			if kids, err := h.svc.List(r.Context(), full); err == nil {
				e.Size = int64(len(h.visible(r, v, full, kids)))
			}
			out = append(out, e)
		}
	}
	return out
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request, rel string, entries []Entry, exists bool) error {
	data := h.data(r, rel, "Index")
	data.DirExists = exists
	data.Paths = make([]pathItem, 0, len(entries))
	v := h.view(r)
	for _, e := range entries {
		it := toItem(e)
		it.Link = v.CanLink(path.Join(rel, e.Name))
		data.Paths = append(data.Paths, it)
	}
	if r.URL.Query().Has("json") {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		return json.NewEncoder(w).Encode(data)
	}
	return h.pages.Index(w, r, http.StatusOK, data)
}

func (h *Handler) data(r *http.Request, rel, kind string) indexData {
	href := "/"
	if rel != "." {
		href = "/" + rel
		if kind == "Index" {
			href += "/"
		}
	}
	v := h.view(r)
	dir := rel
	if kind != "Index" {
		dir = path.Dir(rel)
	}
	d := indexData{
		Href: href, Kind: kind, URIPrefix: "/",
		AllowUpload: v.Can(dir, true), AllowDelete: v.Can(dir, true), AllowSearch: true, AllowArchive: v.Can(dir, false),
		Node: h.node(),
	}
	if p := auth.PrincipalFrom(r.Context()); p != nil {
		d.User, d.Admin = p.User.Name, p.Admin()
	}
	return d
}

func (h *Handler) file(w http.ResponseWriter, r *http.Request, rel string) error {
	f, info, err := h.svc.Open(r.Context(), rel)
	if err != nil {
		return err
	}
	defer f.Close()
	// Type by extension only: sniffing could turn an unknown file into HTML. An
	// uploaded HTML or SVG file must not run scripts with the user's session.
	ctype := mime.TypeByExtension(path.Ext(rel))
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	if strings.Contains(ctype, "html") || strings.Contains(ctype, "xml") || strings.Contains(ctype, "svg") {
		w.Header().Set("Content-Security-Policy", "sandbox")
	}
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Cache-Control", "no-cache")
	if r.URL.Query().Has("download") {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(rel)}))
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
	return nil
}

func (h *Handler) zip(w http.ResponseWriter, r *http.Request, rel string) error {
	name := path.Base(rel)
	if rel == "." {
		name = "syncem"
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name + ".zip"}))
	if r.Method == http.MethodHead {
		return nil
	}
	if err := h.svc.Zip(r.Context(), rel, w); err != nil {
		// Headers are gone; the truncated archive tells the client it failed.
		h.log.Warn("zip aborted", "path", rel, "err", err)
	}
	return nil
}

func toItem(e Entry) pathItem {
	t := "File"
	if e.Dir {
		t = "Dir"
	}
	if e.Symlink {
		t = "Symlink" + t
	}
	return pathItem{PathType: t, Name: e.Name, MTime: e.ModTime.UnixMilli(), Size: e.Size}
}
