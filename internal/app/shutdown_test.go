package app_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/app"
	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/config"
)

func TestClosingMemberStopsPolicyCacheWrites(t *testing.T) {
	control := apptest.Start(t, apptest.Options{})
	pollStarted := make(chan struct{})
	pollCancelled := make(chan struct{})
	releasePoll := make(chan struct{})
	var first sync.Once
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/cluster/policy" {
			first.Do(func() {
				close(pollStarted)
				select {
				case <-r.Context().Done():
					close(pollCancelled)
				case <-releasePoll:
				}
			})
		}
		control.App.Router.ServeHTTP(w, r)
	}))
	defer front.Close()
	release := sync.OnceFunc(func() { close(releasePoll) })
	defer release()
	code, _, err := control.App.Control.CreateJoinCode([]string{front.URL})
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Server{Root: t.TempDir(), StateDir: t.TempDir(), Addr: "127.0.0.1:0", Join: code}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if _, err := app.New(ctx, cfg, log, "test"); !errors.Is(err, app.ErrJoined) {
		t.Fatalf("join: %v", err)
	}
	member, err := app.New(ctx, cfg, log, "test")
	if err != nil {
		t.Fatal(err)
	}
	closeMember := sync.OnceFunc(member.Close)
	defer closeMember()
	select {
	case <-pollStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("member did not request policy")
	}

	closeMember()
	select {
	case <-pollCancelled:
		return
	case <-time.After(2 * time.Second):
	}
	if err := os.RemoveAll(cfg.StateDir); err != nil {
		t.Fatal(err)
	}
	release()
	cache := filepath.Join(cfg.StateDir, "policy.json")
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(cache); err == nil {
			t.Fatal("policy.json was written after the member closed and its state directory was removed")
		}
	}
	t.Fatal("policy poll remained active after the member closed")
}
