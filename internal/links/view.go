package links

import (
	"net/http"

	"github.com/Thanhbinh1905/syncem/internal/files"
)

// viewed looks for the cookie of an earlier view; see Store.Viewed.
func (h *Handler) viewed(r *http.Request, l Link) (again, owed bool) {
	for _, c := range r.Cookies() {
		if c.Name == resumeCookie {
			a, o := h.store.Viewed(c.Value, l.ID)
			again, owed = again || a, owed || o
		}
	}
	return again, owed
}

// view sends a shared HTML file to the frame in the link's page, counting it
// unless this browser viewed it already (again).
func (h *Handler) view(w http.ResponseWriter, r *http.Request, l Link, real, full string, again bool) {
	f, info, err := h.svc.Open(r.Context(), real)
	if err != nil {
		h.gone(w, r)
		return
	}
	defer f.Close()
	out := w
	if r.Method == http.MethodGet && !again {
		out = &download{ResponseWriter: w, h: h, r: r, l: l, path: full, version: version(full, info), size: info.Size(), view: true, base: w.Header().Clone()}
	}
	if err := files.ServeHTML(out, r, f, h.pages.AssetURL("share-frame.js")); err != nil {
		h.log.Warn("public link view", "link", l.ID, "err", err)
		h.gone(w, r)
	}
}
