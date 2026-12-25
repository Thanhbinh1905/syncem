// Package server is the HTTP router: routes, middleware and the one place where
// errors become status codes.
package server

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/files"
	"github.com/Thanhbinh1905/syncem/internal/links"
	"github.com/Thanhbinh1905/syncem/internal/manage"
	"github.com/Thanhbinh1905/syncem/internal/theme"
	"github.com/Thanhbinh1905/syncem/internal/transport"
	"github.com/Thanhbinh1905/syncem/web"
)

// Deps are the handlers the router dispatches to.
type Deps struct {
	Login  *auth.Handler
	Manage *manage.Handler
	Files  *files.Handler
	Links  *links.Handler
	DAV    http.Handler
	Health http.Handler
	Pages  *web.Pages
	Themes http.Handler // serves theme.Prefix
}

// New builds the router. allowHTTP accepts plain HTTP from any address.
func New(log *slog.Logger, d Deps, allowHTTP bool) http.Handler {
	h := func(fn func(http.ResponseWriter, *http.Request) error) http.Handler {
		return handle(log, fn)
	}
	assets := d.Pages.Assets()
	login := d.Login
	form := func(fn func(http.ResponseWriter, *http.Request) error) http.Handler { return h(sameOriginForm(fn)) }

	mux := http.NewServeMux()
	mux.Handle(web.AssetsPrefix, assets)
	mux.Handle("GET "+theme.Prefix, d.Themes)
	mux.Handle("GET /apple-touch-icon.png", assets)
	mux.Handle("GET /healthz", d.Health)
	mux.HandleFunc("GET /__syncem/handoff", func(w http.ResponseWriter, r *http.Request) { _ = d.Pages.Handoff(w, r) })
	mux.Handle("/login", form(login.Login))
	mux.Handle("GET /logout", h(login.LogoutPage))
	mux.Handle("/setup", form(login.Setup))
	mux.Handle("/invite/{token}", form(login.Invite))
	mux.Handle("POST /api/session", h(login.Session))
	mux.Handle("DELETE /api/session", h(login.Logout))
	mux.Handle("POST /api/token", h(login.Token))
	mux.Handle("DELETE /api/token", h(login.RevokeToken))
	mux.Handle("GET /api/handoff", login.Guard(h(login.Handoff)))
	d.Manage.Register(mux, login.Guard)
	d.Links.Register(mux, login.Guard)
	mux.Handle("/dav/", login.BasicGuard(d.DAV))
	mux.Handle("/dav", http.RedirectHandler("/dav/", http.StatusMovedPermanently))
	mux.Handle("/", login.Guard(h(d.Files.Serve)))
	return logRequests(log, transport.PlainGuard(allowHTTP, csrf(sameSite(secure(mux)))))
}

// csrf asks state-changing API calls for a custom header, which a page on
// another site cannot send without a CORS preflight that this server refuses.
func csrf(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			p := r.URL.Path
			publicLogin := r.Method == http.MethodPost && (p == "/api/token" || p == "/api/device/start" || p == "/api/device/poll")
			if strings.HasPrefix(p, "/api/") && !publicLogin && !strings.HasPrefix(p, "/api/cluster/") && r.Header.Get("X-Syncem") == "" {
				http.Error(w, "missing X-Syncem header", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// sameOriginForm refuses a form sent from another origin. The pages that start
// a session use it.
func sameOriginForm(next func(http.ResponseWriter, *http.Request) error) func(http.ResponseWriter, *http.Request) error {
	protection := http.NewCrossOriginProtection()
	return func(w http.ResponseWriter, r *http.Request) error {
		seen := *r
		// Behind a proxy, Host may not be the host the browser asked for.
		_, seen.Host, _ = strings.Cut(auth.Origin(r), "://")
		if protection.Check(&seen) != nil {
			return auth.ErrForbidden
		}
		return next(w, r)
	}
}

// sameSite keeps cookies out of cross-site requests in both directions, except
// when they open a page in a tab. Browsers do this themselves for SameSite=Lax
// cookies, but WebKit does not for requests from a sandboxed frame, where
// files.ServeHTML puts uploaded pages.
func sameSite(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" && r.Header.Get("Sec-Fetch-Dest") != "document" {
			r.Header.Del("Cookie")
			w = &cookielessWriter{ResponseWriter: w}
		}
		next.ServeHTTP(w, r)
	})
}

type cookielessWriter struct {
	http.ResponseWriter
	headed bool
}

func (c *cookielessWriter) WriteHeader(code int) {
	c.headed = true
	c.Header().Del("Set-Cookie")
	c.ResponseWriter.WriteHeader(code)
}

func (c *cookielessWriter) Write(b []byte) (int, error) {
	if !c.headed {
		c.WriteHeader(http.StatusOK)
	}
	return c.ResponseWriter.Write(b)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (c *cookielessWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

func handle(log *slog.Logger, fn func(http.ResponseWriter, *http.Request) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			status := statusOf(err)
			if status == http.StatusInternalServerError {
				log.Error("request failed", "method", r.Method, "path", r.URL.Path, "err", err)
			}
			var throttled *auth.ThrottledError
			if errors.As(err, &throttled) {
				w.Header().Set("Retry-After", strconv.Itoa(int(throttled.Wait.Seconds())+1))
			}
			key, params := message(err, status)
			http.Error(w, web.T(web.LanguageFromRequest(r), key, params...), status)
		}
	})
}

func statusOf(err error) int {
	var throttled *auth.ThrottledError
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, files.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, files.ErrExists), errors.Is(err, files.ErrIsDir):
		return http.StatusConflict
	case errors.Is(err, files.ErrInvalidPath):
		return http.StatusBadRequest
	case errors.Is(err, files.ErrForbidden), errors.Is(err, auth.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, files.ErrOtherUser):
		return http.StatusPreconditionFailed
	case errors.Is(err, files.ErrQuota):
		return http.StatusInsufficientStorage
	case errors.Is(err, auth.ErrNotControl):
		return http.StatusConflict
	case errors.Is(err, files.ErrMethod), errors.Is(err, auth.ErrMethodNotAllowed):
		return http.StatusMethodNotAllowed
	case errors.Is(err, auth.ErrBadCredentials), errors.Is(err, auth.ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(err, auth.ErrPolicyUnavailable):
		return http.StatusServiceUnavailable
	case errors.As(err, &throttled):
		return http.StatusTooManyRequests
	case errors.As(err, &tooBig):
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusInternalServerError
}

// message keeps internal details (file system paths) out of 500 responses.
func message(err error, status int) (string, []any) {
	var throttled *auth.ThrottledError
	if errors.As(err, &throttled) {
		secs := int(throttled.Wait.Seconds()) + 1
		return web.Plural("errors.rateLimit", secs), []any{strconv.Itoa(secs)}
	}
	switch {
	case status == http.StatusInternalServerError:
		return "errors.internal", nil
	case errors.Is(err, files.ErrNotFound), errors.Is(err, control.ErrNotFound):
		return "errors.notFound", nil
	case errors.Is(err, files.ErrExists), errors.Is(err, control.ErrExists):
		return "errors.exists", nil
	case errors.Is(err, files.ErrInvalidPath):
		return "errors.invalidPath", nil
	case errors.Is(err, files.ErrIsDir):
		return "errors.isDirectory", nil
	case errors.Is(err, files.ErrMethod), errors.Is(err, auth.ErrMethodNotAllowed):
		return "errors.methodNotAllowed", nil
	case errors.Is(err, files.ErrOtherUser):
		return "errors.otherUser", nil
	case errors.Is(err, files.ErrQuota):
		return "errors.quota", nil
	case errors.Is(err, files.ErrForbidden), errors.Is(err, auth.ErrForbidden):
		return "errors.forbidden", nil
	case errors.Is(err, auth.ErrUnauthorized):
		return "errors.unauthorized", nil
	case errors.Is(err, auth.ErrPolicyUnavailable):
		return "errors.policyUnavailable", nil
	case errors.Is(err, auth.ErrNotControl):
		return "errors.notControl", nil
	case errors.Is(err, auth.ErrBadCredentials):
		return "errors.wrongCredentials", nil
	case errors.Is(err, control.ErrBadCode):
		return "errors.badCode", nil
	case errors.Is(err, control.ErrInvalid):
		return "errors.invalidInput", nil
	case errors.Is(err, control.ErrNodeUnknown):
		return "errors.unknownNode", nil
	case errors.Is(err, control.ErrSetupDone):
		return "errors.setupDone", nil
	case errors.Is(err, control.ErrLastAdmin):
		return "errors.lastAdmin", nil
	case errors.As(err, new(*http.MaxBytesError)):
		return "errors.requestTooLarge", nil
	}
	return "errors.requestFailed", []any{err.Error()}
}

func secure(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (s *statusWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(b)
	s.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		level := slog.LevelDebug
		if sw.status >= 500 {
			level = slog.LevelWarn
		}
		if strings.HasPrefix(r.URL.Path, web.AssetsPrefix) && !strings.HasPrefix(r.URL.Path, links.Prefix) {
			level = slog.LevelDebug - 4
		}
		log.Log(r.Context(), level, "http", "method", r.Method, "path", logPath(r.URL.Path), "status", sw.status,
			"bytes", sw.bytes, "dur", time.Since(start).Round(time.Millisecond), "ip", auth.ClientIP(r))
	})
}

// logPath keeps the secret of a public link out of the log.
func logPath(p string) string {
	if strings.HasPrefix(p, links.Prefix) {
		return links.Prefix + "…"
	}
	return p
}
