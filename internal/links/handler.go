package links

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"mime"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/files"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/web"
)

// Prefix starts every public link URL: Prefix + secret.
const Prefix = "/__syncem/s/"

// publicKinds are the addresses outsiders can open, best first.
var publicKinds = []string{"domain", "relay", "funnel"}

// Handler serves public link pages to anyone, and the API that signed-in
// users create, list and revoke links with.
type Handler struct {
	store    *Store
	svc      *files.Service
	pages    *web.Pages
	src      auth.Source
	addrs    func() []policy.Addr
	log      *slog.Logger
	now      func() time.Time
	throttle *throttle
}

// NewHandler wires the link endpoints. addrs lists this node's addresses.
func NewHandler(store *Store, svc *files.Service, pages *web.Pages, src auth.Source, addrs func() []policy.Addr, log *slog.Logger, now func() time.Time) *Handler {
	return &Handler{store: store, svc: svc, pages: pages, src: src, addrs: addrs, log: log, now: now, throttle: newThrottle(now)}
}

// Register adds the routes. guard wraps the API, which needs a signed-in user.
func (h *Handler) Register(mux *http.ServeMux, guard func(http.Handler) http.Handler) {
	mux.HandleFunc(Prefix+"{secret}", h.public)
	mux.HandleFunc(Prefix+"{secret}/{rest...}", h.public)
	mux.Handle("GET /api/links", guard(http.HandlerFunc(h.list)))
	mux.Handle("POST /api/links", guard(http.HandlerFunc(h.create)))
	mux.Handle("DELETE /api/links/{id}", guard(http.HandlerFunc(h.revoke)))
}

// Run marks links dead for good when their item disappears or their creator
// loses the right to share it, as the policy changes and once a minute.
func (h *Handler) Run(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	defer h.flush()
	seen, last := int64(-1), time.Time{}
	for {
		if p := h.src.Policy(); p != nil && p.Version > 0 && (p.Version != seen || time.Since(last) > time.Minute) {
			seen, last = p.Version, time.Now()
			h.store.Sweep(h.dead)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		h.flush()
	}
}

func (h *Handler) flush() {
	if err := h.store.Flush(); err != nil {
		h.log.Warn("cannot save public link counters", "err", err)
	}
}

// dead says why a link can never serve again, or "" while it may. A node that
// has no policy yet decides nothing.
func (h *Handler) dead(l Link) string {
	pol := h.src.Policy()
	if pol == nil || pol.Version == 0 {
		return ""
	}
	u, ok := pol.User(l.UserID)
	if !ok || u.Locked {
		return Forbidden
	}
	v := pol.View(u, h.src.NodeID(), nil)
	v.Real = h.svc.Real
	if !v.CanLink(l.Path) {
		return Forbidden
	}
	e, err := h.svc.Stat(context.Background(), l.Path)
	if errors.Is(err, files.ErrNotFound) || err == nil && e.Dir != l.Dir {
		return Missing
	}
	return ""
}

// state is the link's state, checking the item and the creator now, before
// the expiry and the limit: a used-up link may still serve a resume.
func (h *Handler) state(l Link) string {
	if l.Dead != "" {
		return l.Dead
	}
	if why := h.dead(l); why != "" {
		h.store.Sweep(func(x Link) string {
			if x.ID == l.ID {
				return why
			}
			return ""
		})
		return why
	}
	if pol := h.src.Policy(); pol == nil || pol.Version == 0 {
		return Forbidden
	}
	return h.store.State(l)
}

// --- public pages ---

func (h *Handler) public(w http.ResponseWriter, r *http.Request) {
	web.PublicHeaders(w)
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodPost:
	default:
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	secret := r.PathValue("secret")
	l, ok := h.store.Lookup(secret)
	if !ok {
		h.gone(w, r)
		return
	}
	base := Prefix + secret + "/"
	sub := files.Clean(r.PathValue("rest"))
	full := l.Path
	if sub != "." {
		full = path.Join(l.Path, sub)
	}
	download := r.Method != http.MethodPost && (r.URL.Query().Has("download") || l.Dir && sub != "." && !strings.HasSuffix(r.URL.Path, "/"))

	st := h.state(l)
	_, err := r.Cookie(resumeCookie)
	mayResume := st == UsedUp && download && (r.Header.Get("Range") != "" || err == nil)
	if st != Active && !mayResume {
		h.gone(w, r)
		return
	}
	if l.Password != "" && !h.unlocked(r, l) {
		h.password(w, r, l, secret)
		return
	}
	if r.Method == http.MethodPost {
		http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
		return
	}
	if !l.Dir && sub != "." {
		h.gone(w, r)
		return
	}
	real, ok := h.contained(l.Path, full)
	if !ok {
		h.gone(w, r)
		return
	}
	e, err := h.svc.Stat(r.Context(), real)
	if err != nil {
		h.gone(w, r)
		return
	}
	if !e.Dir && sub != "." && strings.HasSuffix(r.URL.Path, "/") {
		http.Redirect(w, r, strings.TrimSuffix(r.URL.EscapedPath(), "/"), http.StatusMovedPermanently)
		return
	}
	switch {
	case e.Dir && r.URL.Query().Has("zip"):
		h.zip(w, r, l, real, full)
	case e.Dir:
		h.folder(w, r, l, base, sub, real)
	case download:
		h.file(w, r, l, real, full)
	case isHTML(full) && r.URL.Query().Has("view"):
		h.view(w, r, l, real, full)
	default:
		mode := "file"
		if isHTML(full) {
			mode = "view"
		}
		h.render(w, r, http.StatusOK, web.ShareView{Mode: mode, Name: path.Base(l.Path), Kind: kindOf(l.Path, false),
			Size: fmtSize(e.Size), Download: base + "?download", View: base + "?view", Note: h.note(r, l)})
	}
}

// contained resolves p and checks it stays inside the shared item, symlinks included.
func (h *Handler) contained(item, p string) (string, bool) {
	realItem, ok := h.svc.Real(item)
	if !ok {
		return "", false
	}
	real, ok := h.svc.Real(p)
	if !ok || !policy.Within(real, realItem) {
		return "", false
	}
	return real, true
}

func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, v web.ShareView) {
	if err := h.pages.Share(w, r, status, v); err != nil {
		h.log.Error("public link page", "err", err)
	}
}

func (h *Handler) gone(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusGone, web.ShareView{Mode: "gone", Framed: r.URL.Query().Has("view")})
}

const passCookie = "syncem_link"

func (h *Handler) unlocked(r *http.Request, l Link) bool {
	ck, err := r.Cookie(passCookie)
	return err == nil && h.store.CheckPassCookie(l, ck.Value)
}

func (h *Handler) password(w http.ResponseWriter, r *http.Request, l Link, secret string) {
	view := web.ShareView{Mode: "password"}
	if r.Method != http.MethodPost {
		h.render(w, r, http.StatusUnauthorized, view)
		return
	}
	ip := auth.ClientIP(r)
	done, wait := h.throttle.attempt(limit{"ip " + ip, maxClientFailures, clientChecks, true}, limit{"link " + l.ID, maxLinkFailures, linkChecks, false})
	if done == nil {
		secs := int(wait.Seconds()) + 1
		w.Header().Set("Retry-After", strconv.Itoa(secs))
		view.Error = web.T(web.LanguageFromRequest(r), web.Plural("errors.rateLimit", secs), secs)
		h.render(w, r, http.StatusTooManyRequests, view)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	ok := control.CheckPassword(l.Password, r.PostFormValue("password"))
	done(ok)
	if !ok {
		h.log.Warn("public link: wrong password", "link", l.ID, "ip", ip)
		view.Error = web.T(web.LanguageFromRequest(r), "share.password.wrong")
		h.render(w, r, http.StatusUnauthorized, view)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: passCookie, Value: h.store.PassCookie(l), Path: Prefix + secret,
		MaxAge: int(PassTTL.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: auth.IsHTTPS(r)})
	http.Redirect(w, r, r.URL.Path, http.StatusSeeOther)
}

func (h *Handler) folder(w http.ResponseWriter, r *http.Request, l Link, base, sub, real string) {
	if sub != "." && !strings.HasSuffix(r.URL.Path, "/") {
		http.Redirect(w, r, r.URL.EscapedPath()+"/", http.StatusMovedPermanently)
		return
	}
	entries, err := h.svc.List(r.Context(), real)
	if err != nil {
		h.gone(w, r)
		return
	}
	realItem, _ := h.svc.Real(l.Path)
	here := base
	if sub != "." {
		here += escape(sub) + "/"
	}
	v := web.ShareView{Mode: "folder", Name: path.Base(l.Path), Zip: here + "?zip", Note: h.note(r, l), Entries: []web.ShareEntry{}}
	lang := web.LanguageFromRequest(r)
	for _, e := range entries {
		child := path.Join(real, e.Name)
		if e.Symlink {
			if target, ok := h.svc.Real(child); !ok || !policy.Within(target, realItem) {
				continue
			}
		}
		row := web.ShareEntry{Name: e.Name, Dir: e.Dir, Kind: kindOf(e.Name, e.Dir), Href: here + escape(e.Name)}
		if e.Dir {
			row.Href += "/"
			row.Size = web.T(lang, web.Plural("share.items", e.Size), e.Size)
		} else {
			row.Size = fmtSize(e.Size)
		}
		v.Entries = append(v.Entries, row)
	}
	slices.SortFunc(v.Entries, func(a, b web.ShareEntry) int {
		if a.Dir != b.Dir {
			if a.Dir {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	v.Crumbs = []web.ShareCrumb{{Name: path.Base(l.Path), Href: base}}
	if sub != "." {
		parts := strings.Split(sub, "/")
		for i, p := range parts {
			v.Crumbs = append(v.Crumbs, web.ShareCrumb{Name: p, Href: base + escape(strings.Join(parts[:i+1], "/")) + "/"})
		}
	}
	v.Crumbs[len(v.Crumbs)-1].Href = ""
	h.render(w, r, http.StatusOK, v)
}

const resumeCookie = "syncem_dl"

// file sends one file as an attachment. A GET counts once against the limit and
// gives the browser a cookie to resume that download for free, past the limit.
func (h *Handler) file(w http.ResponseWriter, r *http.Request, l Link, real, full string) {
	ctype := mime.TypeByExtension(path.Ext(real))
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	h.send(w, r, l, real, full, false, map[string]string{
		"Content-Type":            ctype,
		"Content-Security-Policy": "sandbox",
		"Content-Disposition":     mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(full)}),
	})
}

func isHTML(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".html" || ext == ".htm"
}

// view sends a shared HTML file to the frame in the link's page. The sandbox
// gives the file an opaque origin, so its scripts reach neither this origin's
// cookies and storage nor the page around the frame. A sandbox cannot stop a
// top-level page from navigating itself, so any other way of opening the URL
// goes to the link's page. Browsers too old to send Sec-Fetch-Dest get the file
// without scripts.
func (h *Handler) view(w http.ResponseWriter, r *http.Request, l Link, real, full string) {
	sandbox := "sandbox"
	switch r.Header.Get("Sec-Fetch-Dest") {
	case "iframe":
		sandbox = "sandbox allow-scripts"
	case "":
	default:
		http.Redirect(w, r, r.URL.EscapedPath(), http.StatusSeeOther)
		return
	}
	h.send(w, r, l, real, full, true, map[string]string{
		"Content-Type":            "text/html; charset=utf-8",
		"Content-Security-Policy": sandbox + "; frame-ancestors 'self'",
		"X-Frame-Options":         "SAMEORIGIN",
	})
}

// send serves a file with the given headers, counting a GET as download does.
func (h *Handler) send(w http.ResponseWriter, r *http.Request, l Link, real, full string, view bool, headers map[string]string) {
	f, info, err := h.svc.Open(r.Context(), real)
	if err != nil {
		h.gone(w, r)
		return
	}
	defer f.Close()
	if r.Method == http.MethodGet {
		version := fmt.Sprintf("%s|%d|%d", full, info.Size(), info.ModTime().UnixNano())
		start, n := byteRange(r.Header.Get("Range"), info.Size())
		d := &download{ResponseWriter: w, h: h, r: r, l: l, path: full, version: version, size: info.Size(), n: n, view: view, base: w.Header().Clone()}
		for _, c := range r.Cookies() {
			if !view && c.Name == resumeCookie && h.store.Resume(c.Value, l.ID, version, start, n) {
				d.token = c.Value
				r.Header.Del("If-Range")
				break
			}
		}
		defer d.settle()
		w = d
	}
	for k, v := range headers {
		w.Header().Set(k, v)
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func (h *Handler) zip(w http.ResponseWriter, r *http.Request, l Link, real, full string) {
	if r.Method == http.MethodGet {
		if err := h.store.Count(l.ID); err != nil {
			h.gone(w, r)
			return
		}
		h.log.Info("public link zip", "link", l.ID, "path", full, "ip", auth.ClientIP(r))
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(full) + ".zip"}))
	if r.Method == http.MethodHead {
		return
	}
	if err := h.svc.Zip(r.Context(), real, w); err != nil {
		h.log.Warn("public link zip aborted", "link", l.ID, "err", err)
	}
}

// byteRange is the offset and length a Range header asks for. Anything but one
// valid range means the whole file.
func byteRange(h string, size int64) (start, n int64) {
	spec, ok := strings.CutPrefix(h, "bytes=")
	if !ok || strings.Contains(spec, ",") {
		return 0, size
	}
	from, to, ok := strings.Cut(strings.TrimSpace(spec), "-")
	if !ok {
		return 0, size
	}
	if from == "" {
		k, err := strconv.ParseInt(to, 10, 64)
		if err != nil || k <= 0 {
			return 0, size
		}
		k = min(k, size)
		return size - k, k
	}
	a, err := strconv.ParseInt(from, 10, 64)
	if err != nil || a < 0 || a >= size {
		return 0, size
	}
	b := size - 1
	if to != "" {
		if b, err = strconv.ParseInt(to, 10, 64); err != nil || b < a {
			return 0, size
		}
		b = min(b, size-1)
	}
	return a, b - a + 1
}

var errUsedUp = errors.New("public link used up")

// download serves one GET of a file. Without a resume token, it counts the
// download when the response turns out to send content (200 or 206), not for a
// 304, 412 or 416, and issues a token for the rest of it. A view counts the same
// way, and its token is for one download.
type download struct {
	http.ResponseWriter
	h             *Handler
	r             *http.Request
	l             Link
	path, version string
	size, n       int64 // n is the length asked for
	view          bool
	base          http.Header // the headers before the file's own, for the page sent instead of it
	token         string
	headed, gone  bool
	wrote         int64
}

func (d *download) WriteHeader(code int) {
	d.headed = true
	if d.token == "" && (code == http.StatusOK || code == http.StatusPartialContent) {
		if err := d.h.store.Count(d.l.ID); err != nil {
			d.gone = true
			hdr := d.Header()
			clear(hdr)
			maps.Copy(hdr, d.base)
			d.h.gone(d.ResponseWriter, d.r)
			return
		}
		what := "public link download"
		if d.view {
			what = "public link view"
			d.token = d.h.store.IssueView(d.l.ID, d.version, d.size)
		} else {
			d.token = d.h.store.Issue(d.l.ID, d.version, d.size, d.n)
		}
		http.SetCookie(d.ResponseWriter, &http.Cookie{Name: resumeCookie, Value: d.token, Path: d.r.URL.EscapedPath(),
			MaxAge: int(resumeTTL.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: auth.IsHTTPS(d.r)})
		d.h.log.Info(what, "link", d.l.ID, "path", d.path, "ip", auth.ClientIP(d.r))
	}
	d.ResponseWriter.WriteHeader(code)
}

func (d *download) Write(b []byte) (int, error) {
	if !d.headed {
		d.WriteHeader(http.StatusOK)
	}
	if d.gone {
		return 0, errUsedUp
	}
	n, err := d.ResponseWriter.Write(b)
	d.wrote += int64(n)
	return n, err
}

// settle gives back what the token reserved but did not send.
func (d *download) settle() {
	if d.token != "" && !d.view {
		d.h.store.Sent(d.token, d.n, d.wrote)
	}
}

// note tells the visitor how long the link lasts and how many downloads remain.
func (h *Handler) note(r *http.Request, l Link) string {
	lang := web.LanguageFromRequest(r)
	var parts []string
	if l.Expires != 0 {
		parts = append(parts, web.T(lang, "share.note.expires", fmtLeft(lang, time.Unix(l.Expires, 0).Sub(h.now()))))
	}
	if l.Limit > 0 {
		parts = append(parts, web.T(lang, web.Plural("share.note.downloads", l.Limit-l.Used), l.Limit-l.Used))
	}
	return strings.Join(parts, " · ")
}

// --- API for signed-in users ---

// Info describes a link for its creator and for admins.
type Info struct {
	ID       string `json:"id"`
	UserID   string `json:"user_id"`
	UserName string `json:"user_name"`
	Path     string `json:"path"`
	Dir      bool   `json:"dir"`
	Created  int64  `json:"created"`
	Expires  int64  `json:"expires,omitempty"`
	Limit    int64  `json:"limit,omitempty"`
	Used     int64  `json:"used"`
	Password bool   `json:"password"`
	State    string `json:"state"`
}

func (h *Handler) info(l Link) Info {
	name := ""
	if pol := h.src.Policy(); pol != nil {
		if u, ok := pol.User(l.UserID); ok {
			name = u.Name
		}
	}
	return Info{ID: l.ID, UserID: l.UserID, UserName: name, Path: l.Path, Dir: l.Dir, Created: l.Created, Expires: l.Expires,
		Limit: l.Limit, Used: l.Used, Password: l.Password != "", State: h.state(l)}
}

// PublicURLs are this node's addresses that outsiders can open, best first.
func (h *Handler) PublicURLs() []policy.Addr {
	out := []policy.Addr{}
	for _, k := range publicKinds {
		for _, a := range h.addrs() {
			if a.Kind == k {
				out = append(out, a)
			}
		}
	}
	return out
}

type apiError struct {
	status int
	key    string
	code   string
}

func (e *apiError) Error() string { return e.key }

var (
	errScoped   = &apiError{http.StatusForbidden, "errors.scopedToken", ""}
	errNoRight  = &apiError{http.StatusForbidden, "share.errors.notAllowed", ""}
	errNotFound = &apiError{http.StatusNotFound, "errors.notFound", ""}
	errNoPublic = &apiError{http.StatusConflict, "share.errors.noPublicAddress", "no_public_address"}
)

func respond(w http.ResponseWriter, r *http.Request, v any, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		ae := &apiError{http.StatusBadRequest, "errors.invalidData", ""}
		switch {
		case errors.As(err, &ae):
		case errors.Is(err, ErrInvalid):
		case errors.Is(err, ErrNotFound):
			ae = errNotFound
		default:
			ae = &apiError{http.StatusInternalServerError, "errors.internal", ""}
		}
		w.WriteHeader(ae.status)
		body := map[string]string{"error": web.T(web.LanguageFromRequest(r), ae.key)}
		if ae.code != "" {
			body["code"] = ae.code
		}
		_ = json.NewEncoder(w).Encode(body)
		return
	}
	if v == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

type createRequest struct {
	Path     string `json:"path"`
	Expires  string `json:"expires"`
	Limit    int64  `json:"limit"`
	Password string `json:"password"`
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFrom(r.Context())
	if p.Session.Scoped() {
		respond(w, r, nil, errScoped)
		return
	}
	var req createRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		respond(w, r, nil, ErrInvalid)
		return
	}
	rel := files.Clean(req.Path)
	v := p.View
	v.Real = h.svc.Real
	if !v.CanLink(rel) {
		if v.Navigable(rel) {
			respond(w, r, nil, errNoRight)
		} else {
			respond(w, r, nil, errNotFound)
		}
		return
	}
	e, err := h.svc.Stat(r.Context(), rel)
	if err != nil {
		respond(w, r, nil, errNotFound)
		return
	}
	urls := h.PublicURLs()
	if len(urls) == 0 {
		respond(w, r, nil, errNoPublic)
		return
	}
	secret, l, err := h.store.Create(Spec{UserID: p.User.ID, Path: rel, Dir: e.Dir, Expires: req.Expires, Limit: req.Limit, Password: req.Password})
	if err != nil {
		respond(w, r, nil, err)
		return
	}
	h.log.Info("public link created", "user", p.User.Name, "link", l.ID, "path", rel, "expires", l.Expires, "limit", l.Limit, "password", l.Password != "")
	out := make([]map[string]string, 0, len(urls))
	for _, a := range urls {
		out = append(out, map[string]string{"kind": a.Kind, "url": a.URL + Prefix + secret})
	}
	respond(w, r, map[string]any{"link": h.info(l), "url": out[0]["url"], "urls": out}, nil)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFrom(r.Context())
	owner := p.User.ID
	if r.URL.Query().Has("all") && p.Admin() {
		owner = ""
	}
	out := []Info{}
	for _, l := range h.store.List(owner) {
		out = append(out, h.info(l))
	}
	respond(w, r, map[string]any{"links": out, "public": h.PublicURLs(), "node": h.src.NodeID(), "all": owner == ""}, nil)
}

func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	p := auth.PrincipalFrom(r.Context())
	owner := p.User.ID
	if p.Admin() {
		owner = ""
	}
	id := r.PathValue("id")
	if err := h.store.Delete(id, owner); err != nil {
		respond(w, r, nil, err)
		return
	}
	h.log.Info("public link revoked", "user", p.User.Name, "link", id)
	respond(w, r, nil, nil)
}

// --- formatting ---

var kinds = map[string]string{}

func init() {
	for kind, exts := range map[string]string{
		"img": "jpg jpeg png gif webp avif bmp svg heic heif ico",
		"vid": "mp4 mov m4v webm mkv avi",
		"aud": "mp3 m4a aac wav flac ogg opus",
		"zip": "zip rar 7z tar gz tgz bz2 xz zst",
		"doc": "pdf doc docx xls xlsx ppt pptx txt md csv json odt rtf epub",
	} {
		for e := range strings.FieldsSeq(exts) {
			kinds["."+e] = kind
		}
	}
}

// kindOf picks the icon slot for a name, as the file list does.
func kindOf(name string, dir bool) string {
	if dir {
		return "dir"
	}
	if k, ok := kinds[strings.ToLower(path.Ext(name))]; ok {
		return k
	}
	return "file"
}

func fmtSize(n int64) string {
	if n < 1024 {
		return strconv.FormatInt(n, 10) + " B"
	}
	v, units := float64(n), []string{"KB", "MB", "GB", "TB"}
	i := -1
	for v >= 1024 && i < len(units)-1 {
		v /= 1024
		i++
	}
	if v < 10 {
		return strconv.FormatFloat(v, 'f', 1, 64) + " " + units[i]
	}
	return strconv.FormatFloat(v, 'f', 0, 64) + " " + units[i]
}

func fmtLeft(lang string, d time.Duration) string {
	switch {
	case d < time.Hour:
		return web.T(lang, "share.left.minutes", max(1, int(d.Minutes()+.5)))
	case d < 48*time.Hour:
		return web.T(lang, "share.left.hours", int(d.Hours()+.5))
	}
	return web.T(lang, "share.left.days", int(d.Hours()/24+.5))
}

func escape(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return strings.Join(segs, "/")
}
