package manage

import (
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/theme"
	"github.com/Thanhbinh1905/syncem/web"
)

// Themes is what the theme API needs: the node's themes, GitHub, and a way to
// load what the control lists right away.
type Themes struct {
	Registry *theme.Registry
	GitHub   *theme.GitHub
	Sync     func() error
}

func (h *Handler) registerThemes(mux *http.ServeMux, g func(http.HandlerFunc) http.Handler) {
	mux.HandleFunc("GET /api/cluster/themes/{hash}", h.themeArchive)
	mux.Handle("GET /api/themes", g(h.listThemes))
	mux.Handle("PUT /api/me/theme", g(h.account(h.setTheme)))
	mux.Handle("PUT /api/me/language", g(h.account(h.setLanguage)))
	mux.Handle("POST /api/admin/themes/inspect", g(h.admin(h.inspectTheme)))
	mux.Handle("POST /api/admin/themes", g(h.admin(h.installTheme)))
	mux.Handle("DELETE /api/admin/themes/{id...}", g(h.admin(h.removeTheme)))
}

type themeView struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Author      string `json:"author,omitempty"`
	Version     string `json:"version,omitempty"`
	Description string `json:"description,omitempty"`
	Builtin     bool   `json:"builtin"`
	ColorScheme string `json:"color_scheme"`
	ThemeColor  string `json:"theme_color"`
	CSS         string `json:"css"`
	Preview     string `json:"preview"`
	Repo        string `json:"repo,omitempty"`
	Ref         string `json:"ref,omitempty"`
	Release     bool   `json:"release,omitempty"`
	Commit      string `json:"commit,omitempty"`
	Installed   int64  `json:"installed,omitempty"`
}

func viewOf(t *theme.Theme, src *control.ThemeRec) themeView {
	v := themeView{ID: t.ID, Name: t.Manifest.Name, Author: t.Manifest.Author, Version: t.Manifest.Version,
		Description: t.Manifest.Description, Builtin: t.Builtin, ColorScheme: t.Manifest.ColorScheme,
		ThemeColor: t.Manifest.ThemeColor, CSS: t.URL(theme.StylesheetFile), Preview: t.URL(theme.PreviewFile)}
	if src != nil {
		v.Repo, v.Ref, v.Release, v.Commit, v.Installed = src.Repo, src.Ref, src.Release, src.Commit, src.Installed
	}
	return v
}

// listThemes gives the themes this node serves and the user's own.
func (h *Handler) listThemes(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	src := map[string]control.ThemeRec{}
	if c := h.ctrl(); c != nil {
		for _, rec := range c.Themes() {
			src[rec.ID] = rec
		}
	}
	out := []themeView{}
	for _, t := range h.themes.Registry.List() {
		var rec *control.ThemeRec
		if s, ok := src[t.ID]; ok {
			rec = &s
		}
		out = append(out, viewOf(t, rec))
	}
	respond(w, r, map[string]any{
		"themes":      out,
		"current":     h.themes.Registry.Resolve(p.User.Theme).ID,
		"can_install": p.Admin() && h.ctrl() != nil,
	}, nil)
}

// setTheme saves the user's theme (PUT /api/me/theme).
func (h *Handler) setTheme(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Theme string `json:"theme"`
	}
	err := decode(r, &req)
	switch {
	case err != nil:
	case h.ctrl() == nil:
		err = errNotControl
	case h.themes.Registry.Get(req.Theme) == nil:
		err = fail(http.StatusBadRequest, "errors.themeUnknown")
	default:
		id := req.Theme
		if id == theme.DefaultID {
			id = ""
		}
		err = h.ctrl().SetUserTheme(principal(r).User.ID, id)
	}
	if err == nil {
		web.SetThemeCookie(w, r, req.Theme)
	}
	respond(w, r, map[string]string{"theme": req.Theme}, err)
}

// setLanguage saves the user's UI language (PUT /api/me/language).
func (h *Handler) setLanguage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Lang string `json:"lang"`
	}
	err := decode(r, &req)
	switch {
	case err != nil:
	case h.ctrl() == nil:
		err = errNotControl
	case !web.HasLanguage(req.Lang):
		err = fail(http.StatusBadRequest, "errors.languageUnknown")
	default:
		err = h.ctrl().SetUserLanguage(principal(r).User.ID, req.Lang)
	}
	if err == nil {
		web.SetLanguageCookie(w, r, req.Lang)
	}
	respond(w, r, map[string]string{"lang": req.Lang}, err)
}

type inspectView struct {
	themeView
	RepoInfo     theme.RepoInfo `json:"repo_info"`
	Hash         string         `json:"hash"`
	Update       bool           `json:"update"`
	UpToDate     bool           `json:"up_to_date"`
	PreviewImage string         `json:"preview_image"`
}

// inspectTheme downloads and checks a theme from GitHub without installing it.
func (h *Handler) inspectTheme(_ http.ResponseWriter, r *http.Request) (any, error) {
	var req struct {
		Repo string `json:"repo"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	c, err := h.themes.GitHub.Inspect(r.Context(), req.Repo)
	if err != nil {
		return nil, themeError(err)
	}
	m := c.Bundle.Manifest
	v := inspectView{
		themeView: themeView{ID: c.ID, Name: m.Name, Author: m.Author, Version: m.Version, Description: m.Description,
			ColorScheme: m.ColorScheme, ThemeColor: m.ThemeColor, Repo: c.Repo.FullName, Ref: c.Ref, Release: c.Release, Commit: c.Commit},
		RepoInfo:     c.Repo,
		Hash:         c.Bundle.Hash,
		PreviewImage: "data:image/png;base64," + base64.StdEncoding.EncodeToString(c.Bundle.Files[theme.PreviewFile]),
	}
	for _, rec := range h.ctrl().Themes() {
		if rec.ID == c.ID {
			v.Update, v.UpToDate = true, rec.Hash == c.Bundle.Hash
		}
	}
	return v, nil
}

// installTheme installs or updates the theme at one commit of a repository.
func (h *Handler) installTheme(_ http.ResponseWriter, r *http.Request) (any, error) {
	var req struct {
		Repo   string `json:"repo"`
		Commit string `json:"commit"`
		Ref    string `json:"ref"`
		Rel    bool   `json:"release"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	repo, err := theme.ParseRepo(req.Repo)
	if err != nil {
		return nil, themeError(err)
	}
	b, err := h.themes.GitHub.Download(r.Context(), repo, req.Commit)
	if err != nil {
		return nil, themeError(err)
	}
	if err := h.themes.Registry.Store(b); err != nil {
		return nil, err
	}
	rec := control.ThemeRec{ID: theme.IDOf(repo), Hash: b.Hash, Name: b.Manifest.Name, Repo: repo, Ref: req.Ref, Release: req.Rel, Commit: req.Commit}
	if err := h.ctrl().InstallTheme(rec); err != nil {
		return nil, err
	}
	if err := h.themes.Sync(); err != nil {
		h.log.Warn("themes not loaded", "err", err)
	}
	t := h.themes.Registry.Get(rec.ID)
	if t == nil {
		return nil, errors.New("the theme was installed but cannot be loaded")
	}
	h.log.Info("theme installed", "theme", rec.ID, "commit", rec.Commit, "user", principal(r).User.Name)
	return viewOf(t, &rec), nil
}

func (h *Handler) removeTheme(_ http.ResponseWriter, r *http.Request) (any, error) {
	id := r.PathValue("id")
	if err := h.ctrl().RemoveTheme(id); err != nil {
		return nil, err
	}
	if err := h.themes.Sync(); err != nil {
		h.log.Warn("themes not loaded", "err", err)
	}
	h.log.Info("theme removed", "theme", id, "user", principal(r).User.Name)
	return nil, nil
}

// themeArchive hands a stored theme to a member node.
func (h *Handler) themeArchive(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.nodeAuth(r); !ok {
		http.Error(w, "unknown node", http.StatusUnauthorized)
		return
	}
	b, err := h.themes.Registry.Archive(r.PathValue("hash"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	_, _ = w.Write(b)
}

func themeError(err error) error {
	var invalid *theme.Error
	switch {
	case errors.As(err, &invalid):
		return fail(http.StatusUnprocessableEntity, "errors.themeInvalid", invalid.Error())
	case errors.Is(err, theme.ErrBadRepo):
		return fail(http.StatusBadRequest, "errors.themeRepo")
	case errors.Is(err, theme.ErrRepoNotFound):
		return fail(http.StatusNotFound, "errors.themeRepoNotFound")
	case errors.Is(err, theme.ErrRateLimited):
		return fail(http.StatusTooManyRequests, "errors.themeRateLimited")
	}
	return fail(http.StatusBadGateway, "errors.themeGitHub", err.Error())
}
