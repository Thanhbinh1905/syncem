package server

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/links"
	"github.com/Thanhbinh1905/syncem/web"
)

type levels struct{ last slog.Level }

func (l *levels) Enabled(context.Context, slog.Level) bool { return true }
func (l *levels) Handle(_ context.Context, r slog.Record) error {
	l.last = r.Level
	return nil
}
func (l *levels) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *levels) WithGroup(string) slog.Handler      { return l }

func TestPublicLinkRequestsAreLoggedLikePages(t *testing.T) {
	rec := &levels{}
	h := logRequests(slog.New(rec), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/boom") {
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	for p, want := range map[string]slog.Level{
		links.Prefix + "secret":           slog.LevelDebug,
		links.Prefix + "secret/boom":      slog.LevelWarn,
		web.AssetsPrefix + "ui/index.css": slog.LevelDebug - 4,
	} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", p, nil))
		if rec.last != want {
			t.Errorf("%s logged at %v, want %v", p, rec.last, want)
		}
	}
}
