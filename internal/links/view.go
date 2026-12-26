package links

import (
	"net/http"
	"slices"

	"github.com/Thanhbinh1905/syncem/internal/files"
)

// viewed looks for the cookie of an earlier view of the file as it is now; see
// Store.Viewed.
func (h *Handler) viewed(r *http.Request, l Link) (again, owed bool) {
	cookies := r.CookiesNamed(resumeCookie)
	if l.Dir || len(cookies) == 0 {
		return false, false
	}
	real, ok := h.contained(l.Path, l.Path)
	if !ok {
		return false, false
	}
	e, err := h.svc.Stat(r.Context(), real)
	if err != nil {
		return false, false
	}
	for _, c := range cookies {
		a, o := h.store.Viewed(c.Value, l.ID, version(l.Path, e.Size, e.ModTime))
		again, owed = again || a, owed || o
	}
	return again, owed
}

// view sends a shared HTML file to the frame in the link's page, counting it
// unless this browser may see it again for free.
func (h *Handler) view(w http.ResponseWriter, r *http.Request, l Link, real, full string) {
	f, info, err := h.svc.Open(r.Context(), real)
	if err != nil {
		h.gone(w, r)
		return
	}
	defer f.Close()
	out := w
	version := version(full, info.Size(), info.ModTime())
	again := func(c *http.Cookie) bool { return h.store.Review(c.Value, l.ID, version) }
	if r.Method == http.MethodGet && !slices.ContainsFunc(r.CookiesNamed(resumeCookie), again) {
		out = &download{ResponseWriter: w, h: h, r: r, l: l, path: full, version: version, size: info.Size(), view: true, base: w.Header().Clone()}
	}
	if err := files.ServeHTML(out, r, f, h.pages.AssetURL("share-frame.js")); err != nil {
		h.log.Warn("public link view", "link", l.ID, "err", err)
		h.gone(w, r)
	}
}
