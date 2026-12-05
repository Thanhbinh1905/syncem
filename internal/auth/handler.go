package auth

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/web"
)

// Handler serves /login, /logout and the token API, and guards everything else.
type Handler struct {
	svc   *Service
	pages *web.Pages
	log   *slog.Logger
	now   func() time.Time
}

// NewHandler wires the login endpoints.
func NewHandler(svc *Service, pages *web.Pages, log *slog.Logger, now func() time.Time) *Handler {
	return &Handler{svc: svc, pages: pages, log: log, now: now}
}

// Login shows the login page and handles its form.
func (h *Handler) Login(w http.ResponseWriter, r *http.Request) error {
	next := safeNext(r.URL.Query().Get("next"))
	if r.Method != http.MethodPost {
		if _, err := h.svc.Authenticate(r); err == nil {
			http.Redirect(w, r, next, http.StatusSeeOther)
			return nil
		}
		return h.pages.Login(w, http.StatusOK, web.LoginView{Next: next, Remember: true})
	}

	ip := ClientIP(r)
	user := strings.TrimSpace(r.PostFormValue("user"))
	remember := r.PostFormValue("remember") != ""
	view := web.LoginView{User: user, Next: safeNext(r.PostFormValue("next")), Remember: remember}
	err := h.svc.CheckPassword(ip, user, r.PostFormValue("password"))
	var throttled *ThrottledError
	switch {
	case errors.As(err, &throttled):
		view.Error = "Sai quá nhiều lần. Thử lại sau " + strconv.Itoa(int(throttled.Wait.Seconds())+1) + " giây."
		return h.pages.Login(w, http.StatusTooManyRequests, view)
	case err != nil:
		h.log.Warn("login failed", "ip", ip)
		time.Sleep(400 * time.Millisecond)
		view.Error = "Sai tên đăng nhập hoặc mật khẩu."
		return h.pages.Login(w, http.StatusUnauthorized, view)
	}
	h.log.Info("login", "ip", ip, "remember", remember)
	kind := KindSession
	if remember {
		kind = KindRemember
	}
	h.setCookie(w, r, kind)
	http.Redirect(w, r, view.Next, http.StatusSeeOther)
	return nil
}

// Logout clears the session cookie.
func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) error {
	http.SetCookie(w, &http.Cookie{Name: CookieName, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: IsHTTPS(r)})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
	return nil
}

type tokenResponse struct {
	Token string `json:"token"`
	User  string `json:"user"`
}

// Token exchanges Basic credentials for a long-lived bearer token (POST /api/token).
func (h *Handler) Token(w http.ResponseWriter, r *http.Request) error {
	if r.Method != http.MethodPost {
		return ErrMethodNotAllowed
	}
	user, pass, ok := r.BasicAuth()
	if !ok {
		return ErrBadCredentials
	}
	if h.svc.Enabled() {
		if err := h.svc.CheckPassword(ClientIP(r), user, pass); err != nil {
			h.log.Warn("token request failed", "ip", ClientIP(r))
			return err
		}
	}
	token, _ := h.svc.Issue(KindAPI)
	h.log.Info("token issued", "ip", ClientIP(r))
	return writeJSON(w, tokenResponse{Token: token, User: user})
}

// Whoami reports the signed-in user (GET /api/whoami).
func (h *Handler) Whoami(w http.ResponseWriter, r *http.Request) error {
	return writeJSON(w, map[string]string{"user": UserFrom(r.Context())})
}

// ErrMethodNotAllowed is returned for a method an endpoint does not support.
var ErrMethodNotAllowed = errors.New("method not allowed")

// Guard lets authenticated requests through. Browsers asking for a page are sent
// to the login page; other clients get 401 without a Basic challenge, so no
// browser popup appears.
func (h *Handler) Guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t, err := h.svc.Authenticate(r)
		if err != nil {
			var throttled *ThrottledError
			switch {
			case errors.As(err, &throttled):
				http.Error(w, err.Error(), http.StatusTooManyRequests)
			case r.Method == http.MethodGet && strings.Contains(r.Header.Get("Accept"), "text/html"):
				http.Redirect(w, r, "/login?next="+url.QueryEscape(r.URL.RequestURI()), http.StatusSeeOther)
			default:
				w.Header().Set("WWW-Authenticate", `Bearer realm="syncem"`)
				http.Error(w, "unauthorized: run `syncem login`", http.StatusUnauthorized)
			}
			return
		}
		if h.svc.NeedsRenewal(t, h.now()) {
			h.setCookie(w, r, KindRemember)
		}
		next.ServeHTTP(w, r.WithContext(WithUser(r.Context(), t.User)))
	})
}

func (h *Handler) setCookie(w http.ResponseWriter, r *http.Request, kind Kind) {
	token, exp := h.svc.Issue(kind)
	ck := &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   IsHTTPS(r),
	}
	if kind == KindRemember {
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
