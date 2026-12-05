package files

import (
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/web"
)

const (
	searchLimit = 1000
	editMaxSize = 4 << 20
)

// Handler serves the shared folder over HTTP. It speaks the subset of WebDAV the
// UI and the CLI use: GET/HEAD, PUT, DELETE, MKCOL and MOVE with a Destination header.
type Handler struct {
	svc       *Service
	pages     *web.Pages
	log       *slog.Logger
	publicURL string
	authOn    bool
}

// NewHandler wires the file endpoints. publicURL is where tailnet browsers are sent for HTTPS.
func NewHandler(svc *Service, pages *web.Pages, log *slog.Logger, publicURL string, authOn bool) *Handler {
	return &Handler{svc: svc, pages: pages, log: log, publicURL: publicURL, authOn: authOn}
}

// pathItem and indexData are the JSON contract with web/ui/index.js and the CLI.
type pathItem struct {
	PathType string `json:"path_type"` // Dir, SymlinkDir, File, SymlinkFile
	Name     string `json:"name"`
	MTime    int64  `json:"mtime"` // Unix milliseconds
	Size     int64  `json:"size"`  // bytes, or number of children for a directory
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
	Auth         bool       `json:"auth"`
	User         string     `json:"user"`
	PublicURL    string     `json:"public_url,omitempty"`
	Paths        []pathItem `json:"paths"`
	Editable     bool       `json:"editable"`
}

// Serve dispatches on the method.
func (h *Handler) Serve(w http.ResponseWriter, r *http.Request) error {
	rel := Clean(r.URL.Path)
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		return h.get(w, r, rel)
	case http.MethodPut:
		if strings.HasSuffix(r.URL.Path, "/") {
			return ErrInvalidPath
		}
		noClobber := r.Header.Get("If-None-Match") == "*"
		n, err := h.svc.Save(r.Context(), rel, r.Body, noClobber)
		if err != nil {
			return err
		}
		h.log.Info("upload", "path", rel, "bytes", n)
		w.WriteHeader(http.StatusCreated)
	case http.MethodDelete:
		if err := h.svc.Remove(r.Context(), rel); err != nil {
			return err
		}
		h.log.Info("delete", "path", rel)
		w.WriteHeader(http.StatusNoContent)
	case "MKCOL":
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
		if err := h.svc.Move(r.Context(), rel, dst, r.Header.Get("Overwrite") != "F"); err != nil {
			return err
		}
		h.log.Info("move", "from", rel, "to", dst)
		w.WriteHeader(http.StatusCreated)
	default:
		return ErrMethod
	}
	return nil
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request, rel string) error {
	q := r.URL.Query()
	e, err := h.svc.Stat(r.Context(), rel)
	if errors.Is(err, ErrNotFound) && strings.HasSuffix(r.URL.Path, "/") {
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
		return h.index(w, r, rel, entries, true)
	}
	if q.Has("edit") || q.Has("view") {
		kind := "View"
		if q.Has("edit") {
			kind = "Edit"
		}
		data := h.data(r, rel, kind)
		data.Editable = h.svc.IsText(r.Context(), rel, editMaxSize)
		return h.pages.Index(w, http.StatusOK, data)
	}
	return h.file(w, r, rel)
}

func (h *Handler) index(w http.ResponseWriter, r *http.Request, rel string, entries []Entry, exists bool) error {
	data := h.data(r, rel, "Index")
	data.DirExists = exists
	data.Paths = make([]pathItem, 0, len(entries))
	for _, e := range entries {
		data.Paths = append(data.Paths, toItem(e))
	}
	if r.URL.Query().Has("json") {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		return json.NewEncoder(w).Encode(data)
	}
	return h.pages.Index(w, http.StatusOK, data)
}

func (h *Handler) data(r *http.Request, rel, kind string) indexData {
	href := "/"
	if rel != "." {
		href = "/" + rel
		if kind == "Index" {
			href += "/"
		}
	}
	return indexData{
		Href: href, Kind: kind, URIPrefix: "/",
		AllowUpload: true, AllowDelete: true, AllowSearch: true, AllowArchive: true,
		Auth: h.authOn, User: auth.UserFrom(r.Context()), PublicURL: h.publicURL,
	}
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
