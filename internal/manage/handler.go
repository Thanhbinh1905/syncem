// Package manage serves the account, administration and cluster APIs and the
// management page. Everything the web UI can configure goes through here.
package manage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/cluster"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/files"
	"github.com/Thanhbinh1905/syncem/internal/node"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/relay"
	"github.com/Thanhbinh1905/syncem/internal/release"
	"github.com/Thanhbinh1905/syncem/internal/token"
	"github.com/Thanhbinh1905/syncem/web"
	"golang.org/x/net/publicsuffix"
)

// Handler serves /api/me, /api/admin, /api/node, /api/nodes, /api/cluster and the
// management page.
type Handler struct {
	a       *auth.Authenticator
	rt      *node.Runtime
	pages   *web.Pages
	log     *slog.Logger
	version string
	urls    func() []string // control URLs, for member nodes
	themes  Themes
	files   *files.Service
	client  *http.Client
}

// New wires the handler. controlURLs lists where the control is reached from a member node.
func New(a *auth.Authenticator, rt *node.Runtime, pages *web.Pages, log *slog.Logger, version string, controlURLs func() []string, themes Themes, drive *files.Service, client *http.Client) *Handler {
	return &Handler{a: a, rt: rt, pages: pages, log: log, version: version, urls: controlURLs, themes: themes, files: drive, client: client}
}

func (h *Handler) ctrl() *control.Service { return h.a.Control() }

// Register adds the routes. guard wraps routes that need a signed-in user.
func (h *Handler) Register(mux *http.ServeMux, guard func(http.Handler) http.Handler) {
	g := func(fn http.HandlerFunc) http.Handler { return guard(fn) }
	mux.HandleFunc("GET /__syncem/ping", h.ping)
	mux.HandleFunc("OPTIONS /__syncem/ping", h.ping)
	mux.HandleFunc("GET "+control.JoinPath, h.joinPage)
	mux.HandleFunc("POST /api/device/start", h.deviceStart)
	mux.HandleFunc("POST /api/device/poll", h.devicePoll)
	mux.Handle("POST /api/device/review", g(h.deviceReview))
	mux.Handle("POST /api/device/decision", g(h.deviceDecision))
	mux.Handle("GET /device", g(h.devicePage))
	mux.Handle("GET /__syncem/connect", http.RedirectHandler("/device", http.StatusSeeOther))

	mux.HandleFunc("POST /api/cluster/join", h.join)
	mux.HandleFunc("GET /api/cluster/policy", h.policy)
	mux.HandleFunc("POST /api/cluster/heartbeat", h.heartbeat)
	mux.HandleFunc("POST /api/cluster/end-session", h.endSessionFromNode)
	mux.HandleFunc("GET "+peerFoldersPath, h.peerTokenFolders)

	mux.Handle("GET /__syncem/manage", g(h.page))
	mux.Handle("GET /api/nodes", g(h.nodes))
	mux.Handle("GET /api/me", g(h.me))
	mux.Handle("POST /api/me/password", g(h.account(h.password)))
	mux.Handle("GET /api/me/sessions", g(h.account(h.mySessions)))
	mux.Handle("DELETE /api/me/sessions/{id}", g(h.account(h.endMySession)))
	mux.Handle("POST /api/me/tokens", g(h.account(h.newToken)))
	mux.Handle("GET /api/me/token-folders", g(h.account(h.tokenFolders)))

	mux.Handle("GET /api/admin/users", g(h.admin(h.users)))
	mux.Handle("PATCH /api/admin/users/{id}", g(h.admin(h.updateUser)))
	mux.Handle("DELETE /api/admin/users/{id}", g(h.admin(h.deleteUser)))
	mux.Handle("PUT /api/admin/users/{id}/grants", g(h.admin(h.setGrants)))
	mux.Handle("GET /api/admin/invites", g(h.admin(h.invites)))
	mux.Handle("POST /api/admin/invites", g(h.admin(h.createInvite)))
	mux.Handle("DELETE /api/admin/invites/{id}", g(h.admin(h.deleteInvite)))
	mux.Handle("GET /api/admin/sessions", g(h.admin(h.sessions)))
	mux.Handle("DELETE /api/admin/sessions/{id}", g(h.admin(h.endSession)))
	mux.Handle("GET /api/admin/nodes", g(h.admin(h.adminNodes)))
	mux.Handle("GET /api/admin/update", g(h.admin(h.latestRelease)))
	mux.Handle("POST /api/admin/join-codes", g(h.admin(h.joinCode)))
	mux.Handle("DELETE /api/admin/nodes/{id}", g(h.admin(h.removeNode)))
	mux.Handle("PUT /api/admin/nodes/{id}/relay-name", g(h.admin(h.setRelayName)))

	mux.Handle("GET /api/node/access", g(h.nodeAdmin(h.access)))
	mux.Handle("PUT /api/node/access", g(h.nodeAdmin(h.setAccess)))
	mux.Handle("PATCH /api/node/access", g(h.nodeAdmin(h.patchAccess)))
	mux.Handle("POST /api/node/check", g(h.nodeAdmin(h.check)))
	h.registerThemes(mux, g)
}

// --- helpers ---

type apiError struct {
	status int
	msg    string
	params []any
}

func (e *apiError) Error() string { return e.msg }

func fail(status int, msg string, params ...any) error {
	return &apiError{status: status, msg: msg, params: params}
}

var errNotControl = fail(http.StatusConflict, "errors.controlOnly")

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// respond writes v or renders the error in the request language.
func respond(w http.ResponseWriter, r *http.Request, v any, err error) {
	if err != nil {
		status, msg, params := errorOf(err)
		msg = web.T(web.LanguageFromRequest(r), msg, params...)
		writeJSON(w, status, map[string]string{"error": msg})
		return
	}
	if v == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func errorOf(err error) (int, string, []any) {
	var ae *apiError
	switch {
	case errors.As(err, &ae):
		return ae.status, ae.msg, ae.params
	case errors.Is(err, control.ErrNotFound):
		return http.StatusNotFound, "errors.notFound", nil
	case errors.Is(err, control.ErrRelayNameTaken):
		return http.StatusConflict, "errors.relayNameTaken", nil
	case errors.Is(err, control.ErrExists):
		return http.StatusConflict, "errors.userExists", nil
	case errors.Is(err, control.ErrLastAdmin):
		return http.StatusConflict, "errors.lastAdmin", nil
	case errors.Is(err, control.ErrBadCredentials):
		return http.StatusForbidden, "errors.currentPassword", nil
	case errors.Is(err, control.ErrBadCode):
		return http.StatusBadRequest, "errors.codeExpired", nil
	case errors.Is(err, control.ErrScopePath):
		return http.StatusBadRequest, "errors.invalidPath", nil
	case errors.Is(err, control.ErrInvalid):
		msg := err.Error()
		switch {
		case strings.Contains(msg, "password"):
			return http.StatusBadRequest, "errors.passwordLength", nil
		case strings.Contains(msg, "user name"):
			return http.StatusBadRequest, "errors.userName", nil
		case strings.Contains(msg, "unknown machine"):
			return http.StatusBadRequest, "errors.deviceUnknown", nil
		case strings.Contains(msg, "no address"):
			return http.StatusBadRequest, "errors.controlNoAddress", nil
		case strings.Contains(msg, "cannot remove itself"):
			return http.StatusBadRequest, "errors.cannotRemoveControl", nil
		}
		return http.StatusBadRequest, "errors.invalidData", nil
	}
	return http.StatusInternalServerError, "errors.requestFailed", []any{err.Error()}
}

func decode(r *http.Request, v any) error {
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(v); err != nil {
		return fail(http.StatusBadRequest, "errors.unreadableData")
	}
	return nil
}

func principal(r *http.Request) *auth.Principal { return auth.PrincipalFrom(r.Context()) }

// admin allows admins with an unscoped session, on the control only.
func (h *Handler) admin(fn func(http.ResponseWriter, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p := principal(r)
		switch {
		case p == nil || !p.Admin():
			respond(w, r, nil, fail(http.StatusForbidden, "errors.adminOnly"))
		case h.ctrl() == nil:
			respond(w, r, nil, errNotControl)
		default:
			v, err := fn(w, r)
			respond(w, r, v, err)
		}
	}
}

// account keeps a folder-scoped token from managing the account it belongs to:
// it cannot make more tokens, end other sessions or change the password.
func (h *Handler) account(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if p := principal(r); p == nil || p.Session.Scoped() {
			respond(w, r, nil, fail(http.StatusForbidden, "errors.scopedToken"))
			return
		}
		fn(w, r)
	}
}

// nodeAdmin allows admins on any node.
func (h *Handler) nodeAdmin(fn func(http.ResponseWriter, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if p := principal(r); p == nil || !p.Admin() {
			respond(w, r, nil, fail(http.StatusForbidden, "errors.adminOnly"))
			return
		}
		v, err := fn(w, r)
		respond(w, r, v, err)
	}
}

// --- public and cluster ---

func (h *Handler) ping(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	p := h.a.Policy()
	writeJSON(w, http.StatusOK, map[string]any{"node": h.a.NodeID(), "cluster": p.ClusterID,
		"control": p.ControlNode, "control_urls": h.urls()})
}

func (h *Handler) join(w http.ResponseWriter, r *http.Request) {
	if h.ctrl() == nil {
		respond(w, r, nil, errNotControl)
		return
	}
	var req cluster.JoinRequest
	if err := decode(r, &req); err != nil {
		respond(w, r, nil, err)
		return
	}
	settings := h.rt.Settings()
	var inherited control.JoinRelay
	if pairing, err := relay.ParsePairing(settings.RelayCode); err == nil {
		host := relayHostname(settings.RelayHost)
		if host == "" {
			respond(w, r, nil, fail(http.StatusConflict, "errors.relayNameRequired"))
			return
		}
		relayHost, _, _ := net.SplitHostPort(pairing.Addr)
		domain := host
		if apex, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil && host != apex && !strings.EqualFold(host, relayHost) {
			_, domain, _ = strings.Cut(host, ".")
		}
		inherited = control.JoinRelay{Code: settings.RelayCode, Domain: domain}
	}
	if req.RelayName != "" {
		inherited.Name = relayHostname(req.RelayName)
		if inherited.Name == "" {
			respond(w, r, nil, fail(http.StatusConflict, "errors.relayNameRequired"))
			return
		}
		if inherited.Code == "" {
			respond(w, r, nil, fail(http.StatusConflict, "errors.relayUnavailable"))
			return
		}
	}
	ip := auth.ClientIP(r)
	var j control.Joined
	err := h.a.Throttle(ip, func() (err error) {
		j, err = h.ctrl().Join(req.Secret, req.Name, req.Addrs, req.Version, inherited)
		return err
	}, control.ErrBadCode)
	if err != nil {
		h.log.Warn("join refused", "ip", ip, "err", err)
		respond(w, r, nil, err)
		return
	}
	h.log.Info("machine joined", "name", req.Name, "node", j.NodeID, "ip", ip)
	respond(w, r, j, nil)
}

// nodeAuth checks the "Authorization: Node <id>:<secret>" header.
func (h *Handler) nodeAuth(r *http.Request) (string, bool) {
	scheme, value, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	id, secret, ok := strings.Cut(value, ":")
	if !strings.EqualFold(scheme, "node") || !ok || h.ctrl() == nil {
		return "", false
	}
	return id, h.ctrl().NodeAuth(id, secret)
}

func (h *Handler) policy(w http.ResponseWriter, r *http.Request) {
	id, ok := h.nodeAuth(r)
	if !ok {
		// Names the cluster, so a member can tell its own control removing it from
		// a stale address or a proxy that also answers 401.
		if h.ctrl() != nil {
			w.Header().Set("X-Syncem-Cluster", h.ctrl().ClusterID())
		}
		http.Error(w, "unknown node", http.StatusUnauthorized)
		return
	}
	var after int64
	if v := r.URL.Query().Get("v"); v != "" {
		if err := json.Unmarshal([]byte(v), &after); err != nil {
			http.Error(w, "bad version", http.StatusBadRequest)
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	p := h.ctrl().WaitPolicy(ctx, id, after)
	if p.RelayName != "" {
		p.RelayCode = h.rt.Settings().RelayCode
	}
	writeJSON(w, http.StatusOK, p)
}

func (h *Handler) heartbeat(w http.ResponseWriter, r *http.Request) {
	id, ok := h.nodeAuth(r)
	if !ok {
		http.Error(w, "unknown node", http.StatusUnauthorized)
		return
	}
	var hb cluster.Heartbeat
	if err := decode(r, &hb); err != nil {
		respond(w, r, nil, err)
		return
	}
	respond(w, r, nil, h.ctrl().Heartbeat(id, hb.Name, hb.Addrs, hb.Version, hb.AccessWarning))
}

// endSessionFromNode ends the session a user logged out of on a member node.
func (h *Handler) endSessionFromNode(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.nodeAuth(r); !ok {
		http.Error(w, "unknown node", http.StatusUnauthorized)
		return
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := decode(r, &req); err != nil {
		respond(w, r, nil, err)
		return
	}
	// The node shows the token it was given, so it can end only a session it holds.
	claims, err := token.Verify(h.ctrl().Policy().ControlKey, req.Token)
	if err != nil || claims.Cluster != h.ctrl().ClusterID() {
		respond(w, r, nil, fail(http.StatusBadRequest, "errors.invalidToken"))
		return
	}
	respond(w, r, nil, h.ctrl().EndSession(claims.Session, ""))
}

// --- signed-in users ---

type pageData struct {
	User        string        `json:"user"`
	UserID      string        `json:"user_id"`
	Lang        string        `json:"lang"`
	Admin       bool          `json:"admin"`
	Scoped      bool          `json:"scoped"`
	Node        string        `json:"node"`
	NodeName    string        `json:"node_name"`
	Control     bool          `json:"control"`
	ControlNode string        `json:"control_node"`
	ControlURLs []string      `json:"control_urls"`
	Version     string        `json:"version"`
	Origin      string        `json:"origin"`
	Addrs       []policy.Addr `json:"addrs"`
	ConnectLink string        `json:"connect_link,omitempty"`
}

func (h *Handler) page(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	pol := h.a.Policy()
	d := pageData{User: p.User.Name, UserID: p.User.ID, Lang: p.User.Lang, Admin: p.Admin(), Scoped: p.Session.Scoped(),
		Node: h.a.NodeID(), NodeName: h.rt.Name(), Control: h.ctrl() != nil, ControlNode: pol.ControlNode,
		ControlURLs: h.urls(), Version: h.version, Origin: auth.Origin(r), Addrs: h.rt.Addresses()}
	if d.Control {
		d.ConnectLink = h.bestControlAddress(r) + "/__syncem/connect"
	}
	if err := h.pages.Manage(w, r, http.StatusOK, d); err != nil {
		h.log.Error("manage page", "err", err)
	}
}

type nodeView struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Addrs   []policy.Addr `json:"addrs"`
	Self    bool          `json:"self"`
	Control bool          `json:"control"`
	Online  *bool         `json:"online,omitempty"` // known on the control only
}

// nodes lists the nodes the user may see, with their addresses.
func (h *Handler) nodes(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	pol := h.a.Policy()
	out := []nodeView{}
	for _, n := range pol.Nodes {
		if !pol.Visible(p.User, n.ID, p.Session.AccessScopes()) {
			continue
		}
		v := nodeView{ID: n.ID, Name: n.Name, Addrs: n.Addrs, Self: n.ID == h.a.NodeID(), Control: n.ID == pol.ControlNode}
		if v.Self {
			v.Name, v.Addrs = h.rt.Name(), h.rt.Addresses()
		}
		if c := h.ctrl(); c != nil {
			on := c.Online(n.ID)
			v.Online = &on
		}
		out = append(out, v)
	}
	respond(w, r, map[string]any{"nodes": out, "self": h.a.NodeID(), "control": pol.ControlNode, "control_urls": h.urls()}, nil)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	scopes := p.Session.AccessScopes()
	var single *policy.Grant
	if len(scopes) == 1 {
		single = &scopes[0]
	}
	respond(w, r, map[string]any{"id": p.User.ID, "name": p.User.Name, "role": p.User.Role, "session": p.Session.ID,
		"scope": single, "scopes": scopes, "node": h.a.NodeID(), "expires": p.Session.Expires}, nil)
}

func (h *Handler) password(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if h.ctrl() == nil {
		respond(w, r, nil, errNotControl)
		return
	}
	var req struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if err := decode(r, &req); err != nil {
		respond(w, r, nil, err)
		return
	}
	ip := auth.ClientIP(r)
	err := h.a.Throttle(ip, func() error { return h.ctrl().ChangePassword(p.User.ID, req.Old, req.New) }, control.ErrBadCredentials)
	if err != nil {
		respond(w, r, nil, err)
		return
	}
	h.log.Info("password changed", "user", p.User.Name, "ip", ip)
	// Every session ended; keep this browser signed in with a fresh one.
	if p.Cookie {
		ttl := auth.SessionTTL
		if p.Session.Expires != 0 && time.Until(time.Unix(p.Session.Expires, 0)) > auth.SessionTTL+time.Hour {
			ttl = auth.RememberTTL
		}
		tok, sess, err := h.ctrl().NewSession(p.User.ID, policy.KindBrowser, auth.DeviceName(r.UserAgent(), web.LanguageFromRequest(r)), ttl, nil, ip)
		if err != nil {
			respond(w, r, nil, err)
			return
		}
		ck := &http.Cookie{Name: auth.CookieName, Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: auth.IsHTTPS(r)}
		if ttl == auth.RememberTTL {
			ck.Expires = time.Unix(sess.Expires, 0)
			ck.MaxAge = int(time.Until(ck.Expires).Seconds())
		}
		http.SetCookie(w, ck)
	}
	respond(w, r, nil, nil)
}

func (h *Handler) mySessions(w http.ResponseWriter, r *http.Request) {
	if h.ctrl() == nil {
		respond(w, r, nil, errNotControl)
		return
	}
	p := principal(r)
	respond(w, r, map[string]any{"sessions": h.ctrl().Sessions(p.User.ID), "current": p.Session.ID}, nil)
}

func (h *Handler) endMySession(w http.ResponseWriter, r *http.Request) {
	if h.ctrl() == nil {
		respond(w, r, nil, errNotControl)
		return
	}
	respond(w, r, nil, h.ctrl().EndSession(r.PathValue("id"), principal(r).User.ID))
}

type tokenRequest struct {
	Name   string         `json:"name"`
	Scope  *policy.Grant  `json:"scope"`
	Scopes []policy.Grant `json:"scopes"`
	Expect string         `json:"kind"` // agent or mount, for the default name
	Expiry string         `json:"expiry"`
}

func (h *Handler) newToken(w http.ResponseWriter, r *http.Request) {
	if h.ctrl() == nil {
		respond(w, r, nil, errNotControl)
		return
	}
	p := principal(r)
	var req tokenRequest
	if err := decode(r, &req); err != nil {
		respond(w, r, nil, err)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Agent"
		if req.Expect == "mount" {
			name = web.T(web.LanguageFromRequest(r), "manage.drive")
		}
	}
	if req.Scope != nil {
		if req.Scopes != nil {
			respond(w, r, nil, fail(http.StatusBadRequest, "errors.invalidData"))
			return
		}
		if req.Scope.Access == "" {
			req.Scope.Access = policy.Write
		}
		req.Scopes = []policy.Grant{*req.Scope}
	}
	if req.Scopes != nil && len(req.Scopes) == 0 {
		respond(w, r, nil, fail(http.StatusBadRequest, "errors.invalidData"))
		return
	}
	var ttl time.Duration
	switch req.Expiry {
	case "", "90d":
		ttl = control.DefaultTokenTTL
	case "7d":
		ttl = 7 * 24 * time.Hour
	case "30d":
		ttl = 30 * 24 * time.Hour
	case "1y":
		ttl = 365 * 24 * time.Hour
	case "never":
	default:
		respond(w, r, nil, fail(http.StatusBadRequest, "errors.invalidData"))
		return
	}
	tok, sess, err := h.ctrl().NewSession(p.User.ID, policy.KindAPI, name, ttl, req.Scopes, auth.ClientIP(r))
	if err != nil {
		respond(w, r, nil, err)
		return
	}
	h.log.Info("token created", "user", p.User.Name, "name", name, "scoped", sess.Scoped())
	respond(w, r, map[string]any{"token": tok, "session": sess.ID, "user": p.User.Name, "expires": sess.Expires, "server": h.bestControlAddress(r)}, nil)
}

func (h *Handler) bestControlAddress(r *http.Request) string {
	addrs := h.rt.Addresses()
	for _, a := range addrs {
		if strings.HasPrefix(a.URL, "https://") && (a.Kind == "domain" || a.Kind == "relay" || a.Kind == "funnel") {
			return strings.TrimRight(a.URL, "/")
		}
	}
	origin := auth.Origin(r)
	if !strings.HasPrefix(origin, "https://") {
		for _, a := range addrs {
			if strings.HasPrefix(a.URL, "https://") {
				return strings.TrimRight(a.URL, "/")
			}
		}
	}
	return origin
}

// --- admin ---

func (h *Handler) users(http.ResponseWriter, *http.Request) (any, error) {
	return map[string]any{"users": h.ctrl().Users()}, nil
}

func (h *Handler) updateUser(_ http.ResponseWriter, r *http.Request) (any, error) {
	var upd control.UserUpdate
	if err := decode(r, &upd); err != nil {
		return nil, err
	}
	return nil, h.ctrl().UpdateUser(r.PathValue("id"), upd)
}

func (h *Handler) deleteUser(_ http.ResponseWriter, r *http.Request) (any, error) {
	if r.PathValue("id") == principal(r).User.ID {
		return nil, fail(http.StatusBadRequest, "errors.cannotDeleteSelf")
	}
	return nil, h.ctrl().DeleteUser(r.PathValue("id"))
}

func (h *Handler) setGrants(_ http.ResponseWriter, r *http.Request) (any, error) {
	var req struct {
		Grants []policy.Grant `json:"grants"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	return nil, h.ctrl().SetGrants(r.PathValue("id"), req.Grants)
}

func (h *Handler) invites(http.ResponseWriter, *http.Request) (any, error) {
	return map[string]any{"invites": h.ctrl().Invites()}, nil
}

func (h *Handler) createInvite(_ http.ResponseWriter, r *http.Request) (any, error) {
	var spec control.InviteSpec
	if err := decode(r, &spec); err != nil {
		return nil, err
	}
	tok, inv, err := h.ctrl().CreateInvite(spec)
	if err != nil {
		return nil, err
	}
	return map[string]any{"token": tok, "invite": inv}, nil
}

func (h *Handler) deleteInvite(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, h.ctrl().DeleteInvite(r.PathValue("id"))
}

func (h *Handler) sessions(http.ResponseWriter, *http.Request) (any, error) {
	return map[string]any{"sessions": h.ctrl().Sessions("")}, nil
}

func (h *Handler) endSession(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, h.ctrl().EndSession(r.PathValue("id"), "")
}

func (h *Handler) adminNodes(http.ResponseWriter, *http.Request) (any, error) {
	nodes := h.ctrl().Nodes()
	for i := range nodes {
		if nodes[i].Self {
			nodes[i].Name, nodes[i].Addrs = h.rt.Name(), h.rt.Addresses()
			nodes[i].AccessWarning = h.rt.Status().NeedsReview()
		}
	}
	return map[string]any{"nodes": nodes}, nil
}

func (h *Handler) latestRelease(_ http.ResponseWriter, r *http.Request) (any, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	m, err := release.Official(http.DefaultClient).Latest(ctx)
	if err != nil {
		return nil, nil
	}
	older := make(map[string]string)
	for _, n := range h.ctrl().Nodes() {
		if release.Newer(m.Version, n.Version) {
			older[n.ID] = n.Version
		}
	}
	return map[string]any{"version": m.Version, "older": older}, nil
}

func (h *Handler) joinCode(_ http.ResponseWriter, r *http.Request) (any, error) {
	var req struct {
		URLs []string `json:"urls"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	var urls []string
	for _, raw := range req.URLs {
		u, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" ||
			u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
			return nil, fail(http.StatusBadRequest, "errors.joinAddress")
		}
		origin := u.Scheme + "://" + u.Host
		if !slices.Contains(urls, origin) {
			urls = append(urls, origin)
		}
	}
	code, exp, err := h.ctrl().CreateJoinCode(urls)
	if err != nil {
		return nil, err
	}
	base := urls[0]
	for _, u := range urls {
		if strings.HasPrefix(u, "https://") {
			base = u
			break
		}
	}
	return map[string]any{"code": code, "expires": exp, "url": base + control.JoinPath + "#" + code,
		"install_command": strings.ReplaceAll(joinInstall, "{code}", code)}, nil
}

const joinInstall = `installer=$(curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh) && printf '%s\n' '{code}' | sh -c "$installer" sh --user --join-stdin`

func (h *Handler) joinPage(w http.ResponseWriter, r *http.Request) {
	if h.ctrl() == nil {
		http.NotFound(w, r)
		return
	}
	if err := h.pages.Join(w, r, joinInstall); err != nil {
		h.log.Error("join page", "err", err)
	}
}

func relayHostname(s string) string {
	s = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ".")
	if len(s) > 253 || net.ParseIP(s) != nil {
		return ""
	}
	for _, label := range strings.Split(s, ".") {
		if label != control.SanitizeNodeName(label) {
			return ""
		}
	}
	return s
}

func (h *Handler) setRelayName(_ http.ResponseWriter, r *http.Request) (any, error) {
	var req struct {
		Name string `json:"relay_name"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	name := relayHostname(req.Name)
	if name == "" {
		return nil, fail(http.StatusBadRequest, "errors.relayNameRequired")
	}
	if err := h.ctrl().SetRelayName(r.PathValue("id"), name); err != nil {
		return nil, err
	}
	return map[string]string{"relay_name": name}, nil
}

func (h *Handler) removeNode(_ http.ResponseWriter, r *http.Request) (any, error) {
	return nil, h.ctrl().RemoveNode(r.PathValue("id"))
}

// --- this node's access ---

func accessRevision(s cluster.Settings) string {
	data, _ := json.Marshal(s)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func (h *Handler) access(http.ResponseWriter, *http.Request) (any, error) {
	ts := h.rt.Tailscale()
	s := h.rt.Settings()
	revision := accessRevision(s)
	s.RelayCode = ""
	return map[string]any{
		"settings":    s,
		"revision":    revision,
		"status":      h.rt.Status(),
		"addrs":       h.rt.Addresses(),
		"tailscale":   ts.URL,
		"funnel":      ts.Funnel,
		"funnel_port": ts.FunnelPort,
		"foreground":  ts.Foreground,
		"port":        h.rt.Port(),
		"node":        h.a.NodeID(),
		"control":     h.ctrl() != nil,
	}, nil
}

func (h *Handler) setAccess(_ http.ResponseWriter, r *http.Request) (any, error) {
	var req struct {
		cluster.Settings
		Base *cluster.Settings `json:"base"` // the settings the form was built from
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	current := h.rt.Settings()
	req.RelayTarget, req.RelayNote, req.RelayDisabled = current.RelayTarget, "", current.RelayDisabled
	if req.RelayCode == current.RelayCode && req.RelayHost == current.RelayHost {
		req.RelayNote = current.RelayNote
	} else {
		req.RelayDisabled = req.RelayHost == ""
	}
	return h.saveAccess(r, req.Base, req.Settings)
}

func (h *Handler) patchAccess(_ http.ResponseWriter, r *http.Request) (any, error) {
	var req struct {
		Revision  string    `json:"revision"`
		Name      *string   `json:"name"`
		Domain    *string   `json:"domain"`
		TLSAddr   *string   `json:"tls_addr"`
		RelayCode *string   `json:"relay_code"`
		RelayHost *string   `json:"relay_host"`
		Extra     *[]string `json:"extra"`
	}
	if err := decode(r, &req); err != nil {
		return nil, err
	}
	base := h.rt.Settings()
	if req.Revision != accessRevision(base) {
		return nil, fail(http.StatusConflict, "errors.staleSettings")
	}
	s := base
	if req.Name != nil {
		s.Name = *req.Name
	}
	if req.Domain != nil {
		s.Domain = *req.Domain
	}
	if req.TLSAddr != nil {
		s.TLSAddr = *req.TLSAddr
	}
	if req.RelayCode != nil || req.RelayHost != nil {
		if req.RelayCode == nil || req.RelayHost == nil {
			return nil, fail(http.StatusBadRequest, "errors.relayPairing")
		}
		s.RelayCode, s.RelayHost, s.RelayNote = strings.TrimSpace(*req.RelayCode), strings.TrimSpace(*req.RelayHost), ""
		s.RelayDisabled = s.RelayCode == "" && s.RelayHost == ""
		if s.RelayCode != "" {
			if _, err := relay.ParsePairing(s.RelayCode); err != nil {
				return nil, fail(http.StatusBadRequest, "errors.relayPairingCode")
			}
		}
		if s.RelayHost != "" && relayHostname(s.RelayHost) == "" {
			return nil, fail(http.StatusBadRequest, "errors.relayNameRequired")
		}
	}
	if req.Extra != nil {
		s.Extra = *req.Extra
	}
	return h.saveAccess(r, &base, s)
}

func (h *Handler) saveAccess(r *http.Request, base *cluster.Settings, settings cluster.Settings) (any, error) {
	saved, err := h.rt.UpdateFrom(base, settings)
	if errors.Is(err, node.ErrStale) {
		return nil, fail(http.StatusConflict, "errors.staleSettings")
	}
	if err != nil {
		key, params := accessError(err)
		return nil, fail(http.StatusBadRequest, key, params...)
	}
	h.log.Info("access settings changed", "name", saved.Name, "domain", saved.Domain, "relay", saved.RelayHost)
	return h.access(nil, r)
}

func accessError(err error) (string, []any) {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "needs a name"):
		return "errors.deviceNeedsName", nil
	case strings.Contains(msg, "go together"):
		return "errors.domainTLS", nil
	case strings.Contains(msg, "relay needs"):
		return "errors.relayPairing", nil
	case strings.Contains(msg, "not a URL"):
		return "errors.addressScheme", nil
	}
	return "errors.accessSettings", []any{msg}
}

func (h *Handler) check(_ http.ResponseWriter, r *http.Request) (any, error) {
	return map[string]any{"results": h.rt.Check(r.Context(), h.a.NodeID())}, nil
}
