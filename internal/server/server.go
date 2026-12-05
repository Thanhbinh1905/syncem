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
	"github.com/Thanhbinh1905/syncem/internal/files"
	"github.com/Thanhbinh1905/syncem/web"
)

// New builds the router.
func New(log *slog.Logger, login *auth.Handler, fh *files.Handler, pages *web.Pages) http.Handler {
	h := func(fn func(http.ResponseWriter, *http.Request) error) http.Handler {
		return handle(log, fn)
	}
	assets := pages.Assets()

	mux := http.NewServeMux()
	mux.Handle(web.AssetsPrefix, assets)
	mux.Handle("GET /apple-touch-icon.png", assets)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	mux.Handle("/login", h(login.Login))
	mux.Handle("/logout", h(login.Logout))
	mux.Handle("/api/token", h(login.Token))
	mux.Handle("GET /api/whoami", login.Guard(h(login.Whoami)))
	mux.Handle("/", login.Guard(h(fh.Serve)))
	return logRequests(log, secure(mux))
}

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
			http.Error(w, message(err, status), status)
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
	case errors.Is(err, files.ErrMethod), errors.Is(err, auth.ErrMethodNotAllowed):
		return http.StatusMethodNotAllowed
	case errors.Is(err, auth.ErrBadCredentials), errors.Is(err, auth.ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.As(err, &throttled):
		return http.StatusTooManyRequests
	case errors.As(err, &tooBig):
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusInternalServerError
}

// message keeps internal details (file system paths) out of 500 responses.
func message(err error, status int) string {
	switch {
	case status == http.StatusInternalServerError:
		return "internal error"
	case errors.Is(err, files.ErrNotFound):
		return files.ErrNotFound.Error()
	case errors.Is(err, files.ErrExists):
		return files.ErrExists.Error()
	case errors.Is(err, files.ErrInvalidPath):
		return files.ErrInvalidPath.Error()
	}
	return err.Error()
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
		if strings.HasPrefix(r.URL.Path, web.AssetsPrefix) {
			level = slog.LevelDebug - 4
		}
		log.Log(r.Context(), level, "http", "method", r.Method, "path", r.URL.Path, "status", sw.status,
			"bytes", sw.bytes, "dur", time.Since(start).Round(time.Millisecond), "ip", auth.ClientIP(r))
	})
}
