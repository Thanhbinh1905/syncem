package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/token"
	"github.com/Thanhbinh1905/syncem/web"
)

// ErrMethodNotAllowed is returned for a method an endpoint does not support.
var ErrMethodNotAllowed = errors.New("method not allowed")

// ErrNotControl is returned on a member node for what only the control can do.
var ErrNotControl = errors.New("only the control can do this")

// Handler serves login, logout, setup, invites and the token endpoints, and
// guards everything else.
type Handler struct {
	a           *Authenticator
	pages       *web.Pages
	log         *slog.Logger
	now         func() time.Time
	controlURLs func() []string                              // where the control can be reached, for member nodes
	join        func(ctx context.Context, code string) error // joins another cluster from the setup page
	removed     func() bool
	endSession  func(ctx context.Context, id string) error
}

// HandlerConfig holds the optional hooks of a Handler.
type HandlerConfig struct {
	ControlURLs func() []string
	Join        func(ctx context.Context, code string) error
	Removed     func() bool
	EndSession  func(ctx context.Context, token string) error // asks the control to end a token's session, on member nodes
}

// NewHandler wires the login endpoints.
func NewHandler(a *Authenticator, pages *web.Pages, log *slog.Logger, now func() time.Time, cfg HandlerConfig) *Handler {
	h := &Handler{a: a, pages: pages, log: log, now: now, controlURLs: cfg.ControlURLs, join: cfg.Join, removed: cfg.Removed, endSession: cfg.EndSession}
	if h.controlURLs == nil {
		h.controlURLs = func() []string { return nil }
	}
	if h.removed == nil {
		h.removed = func() bool { return false }
	}
	return h
}

func (h *Handler) ctrl() *control.Service { return h.a.ctrl }

func (h *Handler) needsSetup() bool { return h.ctrl() != nil && h.ctrl().NeedsSetup() }

// Login shows the login page and handles its form. On a member node it sends
// the browser to the control's login page.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	next, to := safeNext(q.Get("next")), q.Get("to")
	if r.Method == http.MethodPost {
		next, to = safeNext(r.PostFormValue("next")), r.PostFormValue("to")
	}
	if h.needsSetup() {
		http.Redirect(w, r, "/setup", http.StatusSeeOther)
		return nil
	}
	if r.Method != http.MethodPost {
		if p, err := h.a.Authenticate(r); errors.Is(err, ErrPolicyUnavailable) {
			return err
		} else if err == nil && p.Cookie {
			return h.finish(w, r, p.Token, p.Session, to, next)
		}
		if q.Has("logout-partial") {
			return h.pages.Auth(w, r, http.StatusOK, web.AuthView{Mode: "notice",
				Title: "errors.logoutPartial", Message: "errors.logoutPartialMessage"})
		}
		if h.ctrl() == nil {
			return h.remoteLogin(w, r, next)
		}
		return h.pages.Auth(w, r, http.StatusOK, web.AuthView{Mode: "login", Next: next, To: to, Remember: true})
	}
	if h.ctrl() == nil {
		return ErrNotControl
	}

	ip := ClientIP(r)
	user := strings.TrimSpace(r.PostFormValue("user"))
	remember := r.PostFormValue("remember") != ""
	view := web.AuthView{Mode: "login", User: user, Next: next, To: to, Remember: remember}
	u, err := h.a.CheckPassword(ip, user, r.PostFormValue("password"))
	var throttled *ThrottledError
	switch {
	case errors.As(err, &throttled):
		secs := int(throttled.Wait.Seconds()) + 1
		view.Error = web.Plural("errors.rateLimit", secs)
		view.ErrorParams = []any{strconv.Itoa(secs)}
		return h.pages.Auth(w, r, http.StatusTooManyRequests, view)
	case err != nil:
		h.log.Warn("login failed", "ip", ip, "user", user)
		time.Sleep(400 * time.Millisecond)
		view.Error = "errors.badCredentials"
		return h.pages.Auth(w, r, http.StatusUnauthorized, view)
	}
	tok, sess, err := h.startBrowserSession(w, r, u, remember)
	if err != nil {
		return err
	}
	h.log.Info("login", "user", u.Name, "ip", ip, "remember", remember)
	return h.finish(w, r, tok, sess, to, next)
}

func (h *Handler) remoteLogin(w http.ResponseWriter, r *http.Request, next string) error {
	if h.removed() {
		return h.pages.Auth(w, r, http.StatusServiceUnavailable, web.AuthView{Mode: "notice",
			Title: "errors.removedDevice", Message: "errors.removedDeviceMessage"})
	}
	p := h.a.Policy()
	name := ""
	if n, ok := p.Node(p.ControlNode); ok {
		name = n.Name
	}
	if name == "" {
		name = web.T(web.LanguageFromRequest(r), "auth.controlDevice")
	}
	return h.pages.Auth(w, r, http.StatusOK, web.AuthView{Mode: "remote", Next: next, ControlName: name, ControlURLs: h.controlURLs()})
}

func (h *Handler) startBrowserSession(w http.ResponseWriter, r *http.Request, u policy.User, remember bool) (string, policy.Session, error) {
	ttl := SessionTTL
	if remember {
		ttl = RememberTTL
	}
	tok, sess, err := h.ctrl().NewSession(u.ID, policy.KindBrowser, DeviceName(r.UserAgent(), web.LanguageFromRequest(r)), ttl, nil, ClientIP(r))
	if err != nil {
		return "", policy.Session{}, err
	}
	h.setCookie(w, r, tok, sess)
	return tok, sess, nil
}

// finish sends the browser on after login: to another node's handoff page when
// to names one, else to next.
func (h *Handler) finish(w http.ResponseWriter, r *http.Request, tok string, sess policy.Session, to, next string) error {
	if origin, ok := h.knownOrigin(to); ok && origin != Origin(r) {
		frag := url.Values{"t": {tok}, "n": {next}}
		if h.remembered(sess) {
			frag.Set("r", "1")
		}
		http.Redirect(w, r, origin+"/__syncem/handoff#"+frag.Encode(), http.StatusSeeOther)
		return nil
	}
	http.Redirect(w, r, next, http.StatusSeeOther)
	return nil
}

func (h *Handler) remembered(sess policy.Session) bool {
	return sess.Expires != 0 && time.Unix(sess.Expires, 0).Sub(h.now()) > SessionTTL+time.Hour
}

// knownOrigin accepts only origins of the cluster's nodes, so login cannot be
// used to send a token anywhere else.
func (h *Handler) knownOrigin(to string) (string, bool) {
	if to == "" {
		return "", false
	}
	want := originOf(to)
	if want == "" {
		return "", false
	}
	for _, n := range h.a.Policy().Nodes {
		for _, a := range n.Addrs {
			if originOf(a.URL) == want {
				return want, true
			}
		}
	}
	return "", false
}

func originOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + strings.ToLower(u.Host)
}

// Logout ends the session and clears the cookie (DELETE /api/session). A member
// node asks the control to end it, which ends it on every node. It is not a
// page, because any link could then sign the user out.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) error {
	var err error
	if p, aerr := h.a.Authenticate(r); aerr == nil && p.Cookie {
		switch {
		case h.ctrl() != nil:
			err = h.ctrl().EndSession(p.Session.ID, "")
		case h.endSession != nil:
			err = h.endSession(r.Context(), p.Token)
		}
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: IsHTTPS(r)})
	if err != nil && !errors.Is(err, control.ErrNotFound) {
		h.log.Warn("logout: session not ended on the control", "err", err)
		w.WriteHeader(http.StatusBadGateway)
		return nil
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// LogoutPage asks before signing out. Pages from before DELETE /api/session go
// here when the user signs out.
func (h *Handler) LogoutPage(w http.ResponseWriter, r *http.Request) error {
	if p, err := h.a.Authenticate(r); err != nil || !p.Cookie {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return nil
	}
	return h.pages.Auth(w, r, http.StatusOK, web.AuthView{Mode: "logout"})
}

// Setup creates the first admin, or joins this fresh node to another cluster.
func (h *Handler) Setup(w http.ResponseWriter, r *http.Request) error {
	if !h.needsSetup() {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return nil
	}
	if r.Method != http.MethodPost {
		return h.pages.Auth(w, r, http.StatusOK, web.AuthView{Mode: "setup", Tab: "create", Code: r.URL.Query().Get("code"), CanJoin: h.join != nil})
	}
	ip := ClientIP(r)
	if r.PostFormValue("action") == "join" && h.join != nil {
		setup, code := r.PostFormValue("code"), r.PostFormValue("join_code")
		view := web.AuthView{Mode: "setup", Tab: "join", Code: setup, JoinCode: code, CanJoin: true}
		err := h.a.Throttle(ip, func() error {
			if err := h.ctrl().CheckSetupCode(setup); err != nil {
				return errSetupCode
			}
			return h.join(r.Context(), code)
		}, control.ErrBadCode)
		if err != nil {
			view.Error, view.ErrorParams = joinError(err)
			return h.pages.Auth(w, r, http.StatusBadRequest, view)
		}
		h.log.Info("joined a cluster", "ip", ip)
		return h.pages.Auth(w, r, http.StatusOK, web.AuthView{Mode: "notice", Refresh: "/login",
			Title: "errors.joined", Message: "errors.joinedMessage"})
	}
	name, code := r.PostFormValue("user"), r.PostFormValue("code")
	pw, confirm := r.PostFormValue("password"), r.PostFormValue("confirm")
	view := web.AuthView{Mode: "setup", Tab: "create", User: name, Code: code, CanJoin: h.join != nil}
	if pw != confirm {
		view.Error = "errors.passwordMismatch"
		return h.pages.Auth(w, r, http.StatusBadRequest, view)
	}
	var u policy.User
	err := h.a.Throttle(ip, func() (err error) { u, err = h.ctrl().Setup(code, name, pw); return err }, control.ErrBadCode)
	if err != nil {
		view.Error, view.ErrorParams = userError(err)
		return h.pages.Auth(w, r, http.StatusBadRequest, view)
	}
	if _, _, err := h.startBrowserSession(w, r, u, true); err != nil {
		return err
	}
	h.log.Info("setup done", "admin", u.Name, "ip", ip)
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return nil
}

// Invite lets an invited person pick a password (GET and POST /invite/{token}).
func (h *Handler) Invite(w http.ResponseWriter, r *http.Request) error {
	if h.ctrl() == nil {
		return ErrNotControl
	}
	tok := r.PathValue("token")
	inv, err := h.ctrl().Invite(tok)
	if err != nil {
		return h.pages.Auth(w, r, http.StatusNotFound, web.AuthView{Mode: "notice",
			Title: "errors.inviteExpired", Message: "errors.inviteExpiredMessage"})
	}
	view := web.AuthView{Mode: "invite", InviteName: inv.Name, Reset: inv.UserID != ""}
	if r.Method != http.MethodPost {
		return h.pages.Auth(w, r, http.StatusOK, view)
	}
	pw, confirm := r.PostFormValue("password"), r.PostFormValue("confirm")
	if pw != confirm {
		view.Error = "errors.passwordMismatch"
		return h.pages.Auth(w, r, http.StatusBadRequest, view)
	}
	var u policy.User
	err = h.a.Throttle(ClientIP(r), func() (err error) { u, err = h.ctrl().AcceptInvite(tok, pw); return err }, control.ErrBadCode)
	if err != nil {
		view.Error, view.ErrorParams = userError(err)
		return h.pages.Auth(w, r, http.StatusBadRequest, view)
	}
	if _, _, err := h.startBrowserSession(w, r, u, true); err != nil {
		return err
	}
	h.log.Info("invite accepted", "user", u.Name, "reset", view.Reset)
	http.Redirect(w, r, "/", http.StatusSeeOther)
	return nil
}

func userError(err error) (string, []any) {
	switch {
	case errors.Is(err, control.ErrBadCode):
		return "errors.codeExpired", nil
	case errors.Is(err, control.ErrExists):
		return "errors.userExists", nil
	case errors.Is(err, control.ErrInvalid):
		msg := err.Error()
		switch {
		case strings.Contains(msg, "password"):
			return "errors.passwordLength", nil
		case strings.Contains(msg, "user name"):
			return "errors.userName", nil
		}
		return "errors.invalidData", nil
	}
	var throttled *ThrottledError
	if errors.As(err, &throttled) {
		secs := int(throttled.Wait.Seconds()) + 1
		return web.Plural("errors.rateLimit", secs), []any{strconv.Itoa(secs)}
	}
	return "errors.requestFailed", []any{err.Error()}
}

var errSetupCode = fmt.Errorf("%w: setup code", control.ErrBadCode)

func joinError(err error) (string, []any) {
	if errors.Is(err, errSetupCode) {
		return "errors.setupCode", nil
	}
	if errors.Is(err, control.ErrBadCode) {
		return "errors.joinCode", nil
	}
	var throttled *ThrottledError
	if errors.As(err, &throttled) {
		return userError(err)
	}
	return "errors.controlConnection", []any{err.Error()}
}

type sessionRequest struct {
	Token string `json:"token"`
	// Replace names the signed-in account the person agreed to leave.
	Replace string `json:"replace"`
}

// Session turns a token handed over from another node into this origin's
// session cookie (POST /api/session). It answers 409 with both account names
// when that would replace a different account the request does not name.
func (h *Handler) Session(w http.ResponseWriter, r *http.Request) error {
	var req sessionRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&req); err != nil {
		return ErrUnauthorized
	}
	p, err := h.a.FromToken(r.Context(), req.Token)
	if err != nil {
		return err
	}
	if p.Session.Kind != policy.KindBrowser {
		return ErrUnauthorized
	}
	if ck, err := r.Cookie(CookieName); err == nil {
		current, err := h.a.FromToken(r.Context(), ck.Value)
		if err != nil && !errors.Is(err, ErrUnauthorized) {
			return err
		}
		if err == nil && current.User.ID != p.User.ID && current.User.Name != req.Replace {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			return writeJSON(w, map[string]string{"current": current.User.Name, "new": p.User.Name})
		}
	}
	h.setCookie(w, r, req.Token, p.Session)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Handoff gives the page its own token, to carry the login to another node
// (GET /api/handoff). Only cookie sessions qualify.
func (h *Handler) Handoff(w http.ResponseWriter, r *http.Request) error {
	p := PrincipalFrom(r.Context())
	if p == nil || !p.Cookie {
		return ErrForbidden
	}
	return writeJSON(w, map[string]any{"token": p.Token, "remember": h.remembered(p.Session)})
}

type tokenResponse struct {
	Token     string `json:"token"`
	User      string `json:"user"`
	ClusterID string `json:"cluster_id"`
	NodeID    string `json:"node_id"`
}

// RevokeToken ends the API session of the bearer token used to call it.
func (h *Handler) RevokeToken(w http.ResponseWriter, r *http.Request) error {
	scheme, value, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ErrUnauthorized
	}
	value = strings.TrimSpace(value)
	pol := h.a.Policy()
	claims, err := token.Verify(pol.ControlKey, value)
	if err != nil || claims.Cluster != pol.ClusterID || claims.Kind != policy.KindAPI {
		return ErrUnauthorized
	}
	if h.ctrl() != nil {
		err = h.ctrl().EndSession(claims.Session, claims.User)
	} else {
		err = h.endSession(r.Context(), value)
	}
	if err != nil && !errors.Is(err, control.ErrNotFound) {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// Token exchanges Basic credentials for an API token. A member node points
// the client at the control.
func (h *Handler) Token(w http.ResponseWriter, r *http.Request) error {
	if h.ctrl() == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		return json.NewEncoder(w).Encode(map[string]any{"error": "log in on the control", "control_urls": h.controlURLs()})
	}
	user, pass, ok := r.BasicAuth()
	if !ok {
		return ErrBadCredentials
	}
	ip := ClientIP(r)
	u, err := h.a.CheckPassword(ip, user, pass)
	if err != nil {
		h.log.Warn("token request failed", "ip", ip)
		return err
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" {
		name = "CLI"
	}
	tok, _, err := h.ctrl().NewSession(u.ID, policy.KindAPI, name, control.DefaultTokenTTL, nil, ip)
	if err != nil {
		return err
	}
	h.log.Info("token issued", "user", u.Name, "ip", ip)
	return writeJSON(w, tokenResponse{Token: tok, User: u.Name, ClusterID: h.ctrl().ClusterID(), NodeID: h.ctrl().NodeID()})
}

// Guard lets authenticated requests through. Browsers asking for a page are sent
// to the login page; other clients get 401 without a Basic challenge, so no
// browser popup appears.
func (h *Handler) Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := h.a.Authenticate(r)
		if err != nil {
			var throttled *ThrottledError
			switch {
			case errors.As(err, &throttled):
				http.Error(w, err.Error(), http.StatusTooManyRequests)
			case errors.Is(err, ErrPolicyUnavailable):
				http.Error(w, web.T(web.LanguageFromRequest(r), "errors.policyUnavailable"), http.StatusServiceUnavailable)
			case r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html"):
				target := "/login?next=" + url.QueryEscape(r.URL.RequestURI())
				if h.needsSetup() {
					target = "/setup"
				}
				http.Redirect(w, r, target, http.StatusSeeOther)
			default:
				w.Header().Set("WWW-Authenticate", `Bearer realm="syncem"`)
				http.Error(w, "unauthorized: run `syncem login`", http.StatusUnauthorized)
			}
			return
		}
		next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
	})
}

// BasicGuard is Guard for WebDAV clients: a failure asks for Basic credentials,
// so Finder and Explorer show their login prompt.
func (h *Handler) BasicGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, err := h.a.Authenticate(r)
		if err != nil {
			var throttled *ThrottledError
			if errors.As(err, &throttled) {
				http.Error(w, err.Error(), http.StatusTooManyRequests)
				return
			}
			if errors.Is(err, ErrPolicyUnavailable) {
				http.Error(w, web.T(web.LanguageFromRequest(r), "errors.policyUnavailable"), http.StatusServiceUnavailable)
				return
			}
			w.Header().Set("WWW-Authenticate", `Basic realm="syncem", charset="UTF-8"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
	})
}

func (h *Handler) setCookie(w http.ResponseWriter, r *http.Request, tok string, sess policy.Session) {
	ck := &http.Cookie{
		Name:     CookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   IsHTTPS(r),
	}
	if h.remembered(sess) {
		exp := time.Unix(sess.Expires, 0)
		ck.Expires = exp
		ck.MaxAge = int(exp.Sub(h.now()).Seconds())
	}
	http.SetCookie(w, ck)
}

func safeNext(next string) string {
	if !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") || strings.HasPrefix(next, "/\\") {
		return "/"
	}
	return next
}

func writeJSON(w http.ResponseWriter, v any) error {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	return json.NewEncoder(w).Encode(v)
}

// DeviceName summarizes a User-Agent as "Browser · OS" for the sessions list.
func DeviceName(ua, lang string) string {
	os := "?"
	switch {
	case strings.Contains(ua, "iPhone"):
		os = "iPhone"
	case strings.Contains(ua, "iPad"):
		os = "iPad"
	case strings.Contains(ua, "Android"):
		os = "Android"
	case strings.Contains(ua, "Mac OS X"), strings.Contains(ua, "Macintosh"):
		os = "Mac"
	case strings.Contains(ua, "Windows"):
		os = "Windows"
	case strings.Contains(ua, "Linux"):
		os = "Linux"
	}
	browser := web.T(lang, "auth.browser")
	switch {
	case strings.Contains(ua, "Edg/"):
		browser = "Edge"
	case strings.Contains(ua, "Firefox/"), strings.Contains(ua, "FxiOS"):
		browser = "Firefox"
	case strings.Contains(ua, "Chrome/"), strings.Contains(ua, "CriOS"):
		browser = "Chrome"
	case strings.Contains(ua, "Safari/"):
		browser = "Safari"
	}
	return browser + " · " + os
}
