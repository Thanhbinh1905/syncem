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
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed ui auth.html
var embedded embed.FS

// AssetsPrefix is the URL path under which UI assets are served.
const AssetsPrefix = "/__syncem/"

// Pages renders the HTML pages and serves the UI assets.
type Pages struct {
	assets  fs.FS
	version string
	index   []byte
	manage  []byte
	handoff []byte
	auth    *template.Template
}

// NewPages prepares the embedded templates. The asset URLs carry a content hash,
// so browsers can cache them forever and still pick up a new release.
func NewPages() (*Pages, error) {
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
	p := &Pages{assets: assets, version: version}
	if p.index, err = page("index.html"); err != nil {
		return nil, err
	}
	if p.manage, err = page("manage.html"); err != nil {
		return nil, err
	}
	if p.handoff, err = page("handoff.html"); err != nil {
		return nil, err
	}
	p.auth, err = template.New("auth.html").Funcs(template.FuncMap{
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
	}).ParseFS(embedded, "auth.html")
	if err != nil {
		return nil, err
	}
	return p, nil
}

// Index writes the file browser page with data embedded as base64 JSON.
func (p *Pages) Index(w http.ResponseWriter, r *http.Request, status int, data any) error {
	return writeData(w, r, status, p.index, "__INDEX_DATA__", data)
}

// Manage writes the account and administration page.
func (p *Pages) Manage(w http.ResponseWriter, r *http.Request, status int, data any) error {
	return writeData(w, r, status, p.manage, "__MANAGE_DATA__", data)
}

// Handoff writes the page that receives a login from another node.
func (p *Pages) Handoff(w http.ResponseWriter, r *http.Request) error {
	writeHTML(w, http.StatusOK)
	_, err := w.Write(withLanguage(p.handoff, LanguageFromRequest(r)))
	return err
}

func writeData(w http.ResponseWriter, r *http.Request, status int, page []byte, marker string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	out := bytes.Replace(page, []byte(marker), []byte(base64.StdEncoding.EncodeToString(raw)), 1)
	out = withLanguage(out, LanguageFromRequest(r))
	writeHTML(w, status)
	_, err = w.Write(out)
	return err
}

// AuthView is what the login, setup, invite and notice pages show.
type AuthView struct {
	Lang          string
	Mode          string // login, remote, setup, invite, notice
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
	buf = *bytes.NewBuffer(localizeHTML(buf.Bytes(), v.Lang))
	writeHTML(w, status)
	_, err := buf.WriteTo(w)
	return err
}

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
	page = bytes.Replace(page, []byte(`<html lang="vi">`), []byte(`<html lang="`+lang+`">`), 1)
	return localizeHTML(page, lang)
}

func localizeHTML(page []byte, lang string) []byte {
	for key := range catalogs["vi"] {
		marker := []byte("__MSG_" + key + "__")
		page = bytes.ReplaceAll(page, marker, []byte(template.HTMLEscapeString(T(lang, key))))
	}
	return page
}

func writeHTML(w http.ResponseWriter, status int) {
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
