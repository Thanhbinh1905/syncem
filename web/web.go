// Package web holds the browser UI: static assets, the file browser, the
// management page and the sign-in pages.
package web

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/theme"
)

//go:embed ui auth.html share.html
var embedded embed.FS

// AssetsPrefix is the URL path under which UI assets are served.
const AssetsPrefix = "/__syncem/"

// Pages renders the HTML pages and serves the UI assets.
type Pages struct {
	themes  *theme.Registry
	assets  fs.FS
	version string
	index   []byte
	manage  []byte
	handoff []byte
	join    []byte
	device  []byte
	auth    *template.Template
	share   *template.Template

	// UserTheme returns the theme of the signed-in user of a request, and
	// whether someone is signed in. Pages for nobody use the theme cookie.
	UserTheme func(*http.Request) (string, bool)
	// UserLanguage is the same for the user's language; "" follows the browser.
	UserLanguage func(*http.Request) (string, bool)
}

// NewPages prepares the embedded templates. The asset URLs carry a content hash,
// so browsers can cache them forever and still pick up a new release.
func NewPages(themes *theme.Registry) (*Pages, error) {
	assets, err := fs.Sub(embedded, "ui")
	if err != nil {
		return nil, err
	}
	version, err := hashFS(assets)
	if err != nil {
		return nil, fmt.Errorf("hash assets: %w", err)
	}
	prefix := AssetsPrefix + version + "/"
	page := func(name string) ([]byte, error) {
		b, err := fs.ReadFile(assets, name)
		if err != nil {
			return nil, err
		}
		b = bytes.ReplaceAll(b, []byte("__ASSETS_PREFIX__"), []byte(prefix))
		b = bytes.ReplaceAll(b, []byte("__LANG_CATALOG__"), catalogData)
		return bytes.ReplaceAll(b, []byte("__PATH_PREFIX__"), []byte("/")), nil
	}
	p := &Pages{themes: themes, assets: assets, version: version}
	if p.index, err = page("index.html"); err != nil {
		return nil, err
	}
	if p.manage, err = page("manage.html"); err != nil {
		return nil, err
	}
	if p.handoff, err = page("handoff.html"); err != nil {
		return nil, err
	}
	if p.join, err = page("join.html"); err != nil {
		return nil, err
	}
	if p.device, err = page("device.html"); err != nil {
		return nil, err
	}
	funcs := template.FuncMap{
		"asset": func(name string) string { return prefix + name },
		"json": func(v any) (string, error) {
			b, err := json.Marshal(v)
			return string(b), err
		},
		"dict": func(kv ...any) map[string]any {
			m := map[string]any{}
			for i := 0; i+1 < len(kv); i += 2 {
				m[kv[i].(string)] = kv[i+1]
			}
			return m
		},
	}
	if p.auth, err = template.New("auth.html").Funcs(funcs).ParseFS(embedded, "auth.html"); err != nil {
		return nil, err
	}
	if p.share, err = template.New("share.html").Funcs(funcs).ParseFS(embedded, "share.html"); err != nil {
		return nil, err
	}
	return p, nil
}

// Index writes the file browser page with data embedded as base64 JSON.
func (p *Pages) Index(w http.ResponseWriter, r *http.Request, status int, data any) error {
	return p.writeData(w, r, status, p.index, "__INDEX_DATA__", data, p.Language(w, r))
}

// Manage writes the account and administration page.
func (p *Pages) Manage(w http.ResponseWriter, r *http.Request, status int, data any) error {
	return p.writeData(w, r, status, p.manage, "__MANAGE_DATA__", data, p.Language(w, r))
}

func (p *Pages) Device(w http.ResponseWriter, r *http.Request, data any) error {
	return p.writeData(w, r, http.StatusOK, p.device, "__DEVICE_DATA__", data, LanguageFromRequest(r))
}

// Handoff writes the page that receives a login from another node.
func (p *Pages) Handoff(w http.ResponseWriter, r *http.Request) error {
	out := withLanguage(withTheme(p.handoff, p.Theme(w, r)), LanguageFromRequest(r))
	writeHTML(w, http.StatusOK)
	_, err := w.Write(out)
	return err
}

func (p *Pages) Join(w http.ResponseWriter, r *http.Request, installCommand string) error {
	page := bytes.Replace(p.join, []byte("__JOIN_INSTALL__"), []byte(html.EscapeString(installCommand)), 1)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	page = withLanguage(withTheme(page, p.Theme(w, r)), LanguageFromRequest(r))
	writeHTML(w, http.StatusOK)
	_, err := w.Write(page)
	return err
}

func (p *Pages) writeData(w http.ResponseWriter, r *http.Request, status int, page []byte, marker string, data any, lang string) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	out := bytes.Replace(page, []byte(marker), []byte(base64.StdEncoding.EncodeToString(raw)), 1)
	out = withTheme(out, p.Theme(w, r))
	out = withLanguage(out, lang)
	writeHTML(w, status)
	_, err = w.Write(out)
	return err
}

// ThemeCookie remembers the last theme on this browser, for the pages shown
// before anyone signs in.
const ThemeCookie = "syncem_theme"

// Theme picks the theme of a request: the signed-in user's, else the cookie's,
// else the default. A signed-in page brings the cookie up to date.
func (p *Pages) Theme(w http.ResponseWriter, r *http.Request) *theme.Theme {
	id, signedIn := "", false
	if p.UserTheme != nil {
		id, signedIn = p.UserTheme(r)
	}
	cookie, _ := r.Cookie(ThemeCookie)
	if !signedIn && cookie != nil {
		id = cookie.Value
	}
	t := p.themes.Resolve(id)
	if signedIn && (cookie == nil || cookie.Value != t.ID) {
		SetThemeCookie(w, r, t.ID)
	}
	return t
}

// SetThemeCookie stores a theme ID in the browser for a year.
func SetThemeCookie(w http.ResponseWriter, r *http.Request, id string) {
	http.SetCookie(w, &http.Cookie{Name: ThemeCookie, Value: id, Path: "/", MaxAge: int((365 * 24 * time.Hour).Seconds()),
		SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil})
}

func withTheme(page []byte, t *theme.Theme) []byte {
	return []byte(strings.NewReplacer(
		"__THEME_ID__", template.HTMLEscapeString(t.ID),
		"__THEME_CSS__", t.URL(theme.StylesheetFile),
		"__THEME_COLOR__", t.Manifest.ThemeColor,
		"__THEME_SCHEME__", t.Manifest.ColorScheme,
	).Replace(string(page)))
}

// AuthView is what the login, setup, invite and notice pages show.
type AuthView struct {
	Lang          string
	Mode          string // login, remote, logout, setup, invite, notice
	Error         string
	ErrorParams   []any
	User          string
	Next          string
	To            string
	Remember      bool
	Code          string
	Tab           string // setup: create or join
	CanJoin       bool
	JoinCode      string
	InviteName    string
	Reset         bool
	ControlName   string
	ControlURLs   []string
	Title         string
	Message       string
	MessageParams []any
	Refresh       string
}

// PageTitle is the window title for the mode.
func (v AuthView) T(key string, params ...any) string { return T(v.Lang, key, params...) }

func (v AuthView) PageTitle() string {
	switch v.Mode {
	case "setup":
		return T(v.Lang, "page.setup")
	case "invite":
		return T(v.Lang, "page.invite")
	case "logout":
		return T(v.Lang, "ui.sign-out")
	case "notice":
		return v.Title
	default:
		return T(v.Lang, "page.login")
	}
}

// Auth writes one of the sign-in pages.
func (p *Pages) Auth(w http.ResponseWriter, r *http.Request, status int, v AuthView) error {
	v.Lang = LanguageFromRequest(r)
	if v.Error != "" {
		v.Error = T(v.Lang, v.Error, v.ErrorParams...)
	}
	if v.Mode == "notice" {
		v.Title = T(v.Lang, v.Title)
		v.Message = T(v.Lang, v.Message, v.MessageParams...)
	}
	var buf bytes.Buffer
	if err := p.auth.Execute(&buf, v); err != nil {
		return err
	}
	buf = *bytes.NewBuffer(bytes.ReplaceAll(buf.Bytes(), []byte("__LANG_CATALOG__"), catalogData))
	buf = *bytes.NewBuffer(localizeHTML(withTheme(buf.Bytes(), p.Theme(w, r)), v.Lang))
	writeHTML(w, status)
	_, err := buf.WriteTo(w)
	return err
}

// ShareView is what a public link page shows to a visitor without an account.
type ShareView struct {
	Lang     string
	Mode     string // file, view, folder, password, gone
	Name     string // the shared item, or the folder being listed
	Kind     string // icon slot: dir, img, vid, aud, zip, doc, file
	Size     string
	Download string // "" when none is left
	View     string // the shared page itself, for the frame of mode view
	Zip      string
	Crumbs   []ShareCrumb
	Entries  []ShareEntry
	Note     string
	Error    string
	Framed   bool // shown in the frame of mode view, so this origin may frame it
}

// ShareCrumb is one step of the path inside a shared folder; the last has no Href.
type ShareCrumb struct{ Name, Href string }

// ShareEntry is one row of a shared folder.
type ShareEntry struct {
	Name, Href, Size, Kind string
	Dir                    bool
}

func (v ShareView) T(key string, params ...any) string { return T(v.Lang, key, params...) }

// Share writes a public link page. It is never indexed and sends no referrer,
// so the link's secret does not leak to sites the page links to.
func (p *Pages) Share(w http.ResponseWriter, r *http.Request, status int, v ShareView) error {
	v.Lang = LanguageFromRequest(r)
	var buf bytes.Buffer
	if err := p.share.Execute(&buf, v); err != nil {
		return err
	}
	out := bytes.ReplaceAll(buf.Bytes(), []byte("__LANG_CATALOG__"), catalogData)
	out = localizeHTML(withTheme(out, p.Theme(w, r)), v.Lang)
	PublicHeaders(w)
	csp := PageCSP
	if v.Framed {
		csp = strings.Replace(PageCSP, "frame-ancestors 'none'", "frame-ancestors 'self'", 1)
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
	}
	writePage(w, status, csp)
	_, err := w.Write(out)
	return err
}

// PublicHeaders marks a response to a visitor of a public link.
func PublicHeaders(w http.ResponseWriter) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
}

// AssetURL is the path of a UI asset, for a response this package does not write.
func (p *Pages) AssetURL(name string) string { return AssetsPrefix + p.version + "/" + name }

// Assets serves files under AssetsPrefix/<version>/ and a few well-known root paths.
func (p *Pages) Assets() http.Handler {
	files := http.FileServerFS(p.assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/")
		if rest, ok := strings.CutPrefix(r.URL.Path, AssetsPrefix); ok {
			version, file, _ := strings.Cut(rest, "/")
			name = file
			if version == p.version {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			}
		}
		if name == "" || strings.HasSuffix(name, ".html") {
			http.NotFound(w, r)
			return
		}
		if w.Header().Get("Cache-Control") == "" {
			w.Header().Set("Cache-Control", "public, max-age=86400")
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/" + name
		files.ServeHTTP(w, r2)
	})
}

func withLanguage(page []byte, lang string) []byte {
	page = bytes.Replace(page, []byte(`<html lang="vi"`), []byte(`<html lang="`+lang+`"`), 1)
	return localizeHTML(page, lang)
}

func localizeHTML(page []byte, lang string) []byte {
	for key := range catalogs[defaultLanguage] {
		marker := []byte("__MSG_" + key + "__")
		page = bytes.ReplaceAll(page, marker, []byte(template.HTMLEscapeString(T(lang, key))))
	}
	return page
}

// PageCSP keeps every page, and the theme it wears, to this origin: styles,
// fonts and images come from syncem itself. Pages measure other nodes'
// addresses, so connections may go anywhere. share-view.js frames a data: URL,
// which never has this origin.
const PageCSP = "default-src 'self'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self' data:; " +
	"connect-src 'self' https: http:; frame-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"

func writeHTML(w http.ResponseWriter, status int) { writePage(w, status, PageCSP) }

func writePage(w http.ResponseWriter, status int, csp string) {
	w.Header().Set("Content-Security-Policy", csp)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
}

func hashFS(fsys fs.FS) (string, error) {
	h := sha256.New()
	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		f, err := fsys.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		io.WriteString(h, path)
		_, err = io.Copy(h, f)
		return err
	})
	return hex.EncodeToString(h.Sum(nil))[:10], err
}
