// Package web holds the browser UI: static assets, the file browser page and the login page.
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

//go:embed ui login.html
var embedded embed.FS

// AssetsPrefix is the URL path under which UI assets are served.
const AssetsPrefix = "/__syncem/"

// Pages renders the HTML pages and serves the UI assets.
type Pages struct {
	assets  fs.FS
	version string
	index   []byte
	login   *template.Template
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
	index, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		return nil, err
	}
	prefix := AssetsPrefix + version + "/"
	index = bytes.ReplaceAll(index, []byte("__ASSETS_PREFIX__"), []byte(prefix))
	index = bytes.ReplaceAll(index, []byte("__PATH_PREFIX__"), []byte("/"))

	login, err := template.New("login.html").
		Funcs(template.FuncMap{"asset": func(name string) string { return prefix + name }}).
		ParseFS(embedded, "login.html")
	if err != nil {
		return nil, err
	}
	return &Pages{assets: assets, version: version, index: index, login: login}, nil
}

// Index writes the file browser page with data embedded as base64 JSON.
func (p *Pages) Index(w http.ResponseWriter, status int, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	page := bytes.Replace(p.index, []byte("__INDEX_DATA__"), []byte(base64.StdEncoding.EncodeToString(raw)), 1)
	writeHTML(w, status)
	_, err = w.Write(page)
	return err
}

// LoginView is what the login page shows.
type LoginView struct {
	Error    string
	User     string
	Next     string
	Remember bool
}

// Login writes the login page.
func (p *Pages) Login(w http.ResponseWriter, status int, v LoginView) error {
	var buf bytes.Buffer
	if err := p.login.Execute(&buf, v); err != nil {
		return err
	}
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
		if name == "" || name == "index.html" {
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
