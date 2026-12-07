package manage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/token"
)

const peerFoldersPath = "/api/cluster/token-folders"

type folderSuggestions struct {
	Status  string   `json:"status"`
	Folders []string `json:"folders"`
}

func (h *Handler) tokenFolders(w http.ResponseWriter, r *http.Request) {
	if h.ctrl() == nil {
		respond(w, r, nil, errNotControl)
		return
	}
	q := r.URL.Query()
	raw := strings.TrimSpace(q.Get("path"))
	p := principal(r)
	pol := h.a.Policy()
	n, ok := pol.Node(q.Get("node"))
	if !ok || !pol.Visible(p.User, n.ID, nil) {
		respond(w, r, nil, fail(http.StatusNotFound, "errors.deviceUnknown"))
		return
	}
	if _, ok := policy.ScopePath(raw); !ok {
		respond(w, r, nil, fail(http.StatusBadRequest, "errors.invalidPath"))
		return
	}
	if n.ID == h.a.NodeID() {
		respond(w, r, h.suggestFolders(r.Context(), pol.View(p.User, n.ID, nil), raw), nil)
		return
	}
	out, err := h.remoteFolders(r.Context(), n, raw, h.ctrl().SignFolderLookup(p.User.ID, n.ID, raw))
	respond(w, r, out, err)
}

func (h *Handler) peerTokenFolders(w http.ResponseWriter, r *http.Request) {
	pol := h.a.Policy()
	raw := r.URL.Query().Get("path")
	claims, err := token.Verify(pol.ControlKey, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if err != nil || claims.Cluster != pol.ClusterID || claims.Kind != control.FolderLookupKind || claims.Expires < time.Now().Unix() || claims.Session != control.FolderLookupID(h.a.NodeID(), raw) {
		respond(w, r, nil, fail(http.StatusUnauthorized, "errors.unauthorized"))
		return
	}
	u, ok := pol.User(claims.User)
	if !ok || u.Locked || !pol.Visible(u, h.a.NodeID(), nil) {
		respond(w, r, nil, fail(http.StatusForbidden, "errors.forbidden"))
		return
	}
	if _, ok := policy.ScopePath(raw); !ok {
		respond(w, r, nil, fail(http.StatusBadRequest, "errors.invalidPath"))
		return
	}
	respond(w, r, h.suggestFolders(r.Context(), pol.View(u, h.a.NodeID(), nil), raw), nil)
}

func (h *Handler) remoteFolders(ctx context.Context, n policy.Node, raw, credential string) (folderSuggestions, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	client := *h.client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for _, addr := range n.Addrs {
		if ctx.Err() != nil {
			break
		}
		u, err := url.Parse(addr.URL)
		if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
			continue
		}
		endpoint := url.URL{Scheme: u.Scheme, Host: u.Host, Path: peerFoldersPath, RawQuery: url.Values{"path": {raw}}.Encode()}
		out, ok := fetchFolders(ctx, &client, endpoint.String(), credential)
		if ok {
			return out, nil
		}
	}
	return folderSuggestions{}, fail(http.StatusBadGateway, "token.folderUnavailable")
}

func fetchFolders(ctx context.Context, client *http.Client, endpoint, credential string) (folderSuggestions, bool) {
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return folderSuggestions{}, false
	}
	r.Header.Set("Authorization", "Bearer "+credential)
	res, err := client.Do(r)
	if err != nil {
		return folderSuggestions{}, false
	}
	defer res.Body.Close()
	var out folderSuggestions
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out) != nil {
		return folderSuggestions{}, false
	}
	return out, out.Status != ""
}

func (h *Handler) suggestFolders(ctx context.Context, v policy.View, raw string) folderSuggestions {
	v.Real = h.files.Real
	drive := h.files.Root().FS()
	rel, _ := policy.ScopePath(raw)
	dir, prefix := path.Dir(rel), path.Base(rel)
	if rel == "." || strings.HasSuffix(raw, "/") {
		dir, prefix = rel, ""
	}
	out := folderSuggestions{Status: "unknown", Folders: []string{}}
	if v.Navigable(rel) || v.Can(path.Dir(rel), false) {
		entry, err := fs.Stat(drive, rel)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			out.Status = "missing"
		case err == nil && !entry.IsDir():
			out.Status = "file"
		case err == nil && v.Navigable(rel):
			out.Status = "exists"
		}
	}
	if !v.Navigable(dir) {
		return out
	}
	entries, err := fs.ReadDir(drive, dir)
	if err != nil {
		return out
	}
	prefix = strings.ToLower(prefix)
	for _, e := range entries {
		if ctx.Err() != nil || len(out.Folders) == 12 {
			break
		}
		if !strings.HasPrefix(strings.ToLower(e.Name()), prefix) || (!e.IsDir() && e.Type()&fs.ModeSymlink == 0) {
			continue
		}
		folder := path.Join(dir, e.Name())
		if _, ok := policy.ScopePath(folder); !ok || !v.Navigable(folder) {
			continue
		}
		if !e.IsDir() {
			info, err := fs.Stat(drive, folder)
			if err != nil || !info.IsDir() {
				continue
			}
		}
		out.Folders = append(out.Folders, "/"+folder)
	}
	return out
}
