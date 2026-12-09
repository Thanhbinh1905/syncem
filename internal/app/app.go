// Package app wires a node together: the composition root shared by
// cmd/syncem and the end-to-end tests.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/cluster"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/dav"
	"github.com/Thanhbinh1905/syncem/internal/files"
	"github.com/Thanhbinh1905/syncem/internal/health"
	"github.com/Thanhbinh1905/syncem/internal/links"
	"github.com/Thanhbinh1905/syncem/internal/manage"
	"github.com/Thanhbinh1905/syncem/internal/node"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/server"
	"github.com/Thanhbinh1905/syncem/internal/theme"
	"github.com/Thanhbinh1905/syncem/internal/transport"
	"github.com/Thanhbinh1905/syncem/themes"
	"github.com/Thanhbinh1905/syncem/web"
)

// App is a built node.
type App struct {
	Router  http.Handler
	Control *control.Service // nil on a member node
	Member  *cluster.Member  // nil on the control
	Runtime *node.Runtime
	NodeID  string
	Role    string
	Restart <-chan struct{} // receives when the node joined another cluster

	closers []func()
}

// Close releases what New opened.
func (a *App) Close() {
	for i := len(a.closers) - 1; i >= 0; i-- {
		a.closers[i]()
	}
}

// ErrJoined means the node joined a cluster at start and must be built again.
var ErrJoined = errors.New("joined a cluster")

// New builds a node from its configuration. Background work stops with ctx.
func New(ctx context.Context, cfg config.Server, log *slog.Logger, version string) (*App, error) {
	return NewWithClock(ctx, cfg, log, version, time.Now)
}

func NewWithClock(ctx context.Context, cfg config.Server, log *slog.Logger, version string, now func() time.Time) (*App, error) {
	a := &App{}
	ok := false
	defer func() {
		if !ok {
			a.Close()
		}
	}()
	state := func(name string) string { return filepath.Join(cfg.StateDir, name) }
	if err := os.MkdirAll(cfg.StateDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(cfg.Root, 0o755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(cfg.Root)
	if err != nil {
		return nil, err
	}
	a.closers = append(a.closers, func() { root.Close() })

	client, err := transport.HTTPClient(cfg.CAFile)
	if err != nil {
		return nil, err
	}
	hostname, _ := os.Hostname()
	id, err := cluster.LoadIdentity(state("node.json"))
	if err != nil {
		return nil, err
	}
	a.Role = id.Role
	settings, err := cluster.LoadSettings(state("access.json"), hostname)
	if err != nil {
		return nil, err
	}
	builtins, err := themes.Builtins()
	if err != nil {
		return nil, err
	}
	reg, err := theme.NewRegistry(state("themes"), builtins)
	if err != nil {
		return nil, err
	}
	if cfg.ThemeDir != "" {
		if err := reg.AddLocal(cfg.ThemeDir, func(err error) { log.Warn("theme folder not reloaded", "dir", cfg.ThemeDir, "err", err) }); err != nil {
			return nil, fmt.Errorf("theme folder %s: %w", cfg.ThemeDir, err)
		}
		log.Info("trying out a theme folder: pick \"local\" on the account page", "dir", cfg.ThemeDir)
	}
	pages, err := web.NewPages(reg)
	if err != nil {
		return nil, err
	}
	pages.UserTheme = func(r *http.Request) (string, bool) {
		if p := auth.PrincipalFrom(r.Context()); p != nil {
			return p.User.Theme, true
		}
		return "", false
	}
	pages.UserLanguage = func(r *http.Request) (string, bool) {
		if p := auth.PrincipalFrom(r.Context()); p != nil {
			return p.User.Lang, true
		}
		return "", false
	}
	_, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		return nil, fmt.Errorf("SYNCEM_ADDR: %w", err)
	}

	// The TLS listeners serve the same router, which is built below.
	var router http.Handler
	sup, err := transport.NewSupervisor(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { router.ServeHTTP(w, r) }),
		cfg.StateDir, cfg.ACMEDirectory, client, log)
	if err != nil {
		return nil, err
	}
	a.closers = append(a.closers, sup.Close)
	rt := node.New(state("access.json"), settings, port, cfg.Advertise, sup, client, log)
	a.Runtime = rt

	restartc := make(chan struct{}, 1)
	a.Restart = restartc
	var (
		ctrl        *control.Service
		member      *cluster.Member
		src         auth.Source
		controlURLs func() []string
		join        func(context.Context, string) error
		removed     func() bool
		endSession  func(context.Context, string) error
	)
	switch id.Role {
	case cluster.RoleControl:
		if ctrl, err = control.Open(state("control.json"), settings.Name, now); err != nil {
			return nil, err
		}
		a.closers = append(a.closers, func() { _ = ctrl.Flush() })
		src = ctrl
		controlURLs = func() []string {
			var out []string
			for _, ad := range rt.Addresses() {
				out = append(out, ad.URL)
			}
			return out
		}
		rt.OnChange(func() {
			if err := ctrl.SetSelf(rt.Name(), rt.Addresses(), version); err != nil {
				log.Error("cannot update this node", "err", err)
			}
		})
		if cfg.LegacyPasswordEnvFile != "" && !ctrl.NeedsSetup() {
			command := "syncem setup"
			if cfg.LegacyPasswordEnvFile == config.SystemServerEnvFile {
				command = "sudo syncem setup"
			}
			log.Warn("SYNCEM_PASSWORD is ignored because the control already has an account; for an installer-managed service, run setup to remove the old login lines", "env_file", cfg.LegacyPasswordEnvFile, "command", command)
		} else if cfg.User != "" && cfg.Password != "" {
			// v1 accepted any user name and password; ones that break today's rules
			// leave the setup page to create the admin instead of stopping the server.
			if seeded, err := ctrl.Seed(cfg.User, cfg.Password); err != nil {
				log.Warn("SYNCEM_USER and SYNCEM_PASSWORD were not imported: create the admin on the setup page", "user", cfg.User, "err", err)
			} else if seeded {
				log.Info("imported the first admin from SYNCEM_USER", "user", cfg.User)
			}
		}
		join = func(jctx context.Context, code string) error {
			if !ctrl.NeedsSetup() {
				return errors.New("this machine already has accounts")
			}
			name := rt.Name()
			if cfg.Name != "" {
				name = control.SanitizeNodeName(cfg.Name)
			}
			newID, joined, err := cluster.Join(jctx, client, code, cluster.JoinRequest{
				Name: name, Addrs: rt.Addresses(), Version: version, RelayName: cfg.RelayName,
			})
			if err != nil {
				return err
			}
			s := node.CheckRelayName(jctx, rt.Settings(), joined.RelayName, joined.RelayCode)
			s.Name = joined.Name
			if s.RelayNote != "" {
				log.Warn(s.RelayNote)
			}
			if err := cluster.SaveSettings(state("access.json"), s); err != nil {
				return err
			}
			if err := cluster.SaveIdentity(state("node.json"), newID); err != nil {
				return err
			}
			_ = os.Rename(state("control.json"), state("control.json.unused"))
			log.Info("joined a cluster", "node", newID.NodeID, "cluster", newID.ClusterID)
			go func() {
				time.Sleep(500 * time.Millisecond) // let the page answer first
				restartc <- struct{}{}
			}()
			return nil
		}
		if ctrl.NeedsSetup() {
			if cfg.Join != "" {
				if err := join(ctx, cfg.Join); err != nil {
					return nil, fmt.Errorf("SYNCEM_JOIN: %w", err)
				}
				return nil, ErrJoined
			}
			code := ctrl.SetupCode()
			_ = control.WriteFileAtomic(state("setup-code"), []byte(code+"\n"))
			log.Info("open /setup in a browser to create the admin", "setup_code", code)
		} else {
			_ = os.Remove(state("setup-code"))
		}
		go flushEvery(ctx, ctrl, log)
	case cluster.RoleMember:
		member = cluster.NewMember(id, state("policy.json"), client, log, func() cluster.Heartbeat {
			return cluster.Heartbeat{Name: rt.Name(), Addrs: rt.Addresses(), Version: version, AccessWarning: rt.Status().NeedsReview()}
		}, rt.ApplyRelayName)
		src = member
		controlURLs = member.ControlURLs
		removed = member.Removed
		endSession = member.EndSession
		rt.OnChange(func() { go member.Beat(ctx) })
	}
	a.Control, a.Member, a.NodeID = ctrl, member, src.NodeID()

	var fetchTheme func(string) (io.ReadCloser, error)
	if member != nil {
		fetchTheme = func(hash string) (io.ReadCloser, error) {
			fctx, cancel := context.WithTimeout(ctx, time.Minute)
			rc, err := member.FetchTheme(fctx, hash)
			if err != nil {
				cancel()
				return nil, err
			}
			return struct {
				io.Reader
				io.Closer
			}{rc, closerFunc(func() error { cancel(); return rc.Close() })}, nil
		}
	}
	syncThemes := func() error { return reg.Sync(themeRefs(src.Policy()), fetchTheme) }
	go followThemes(ctx, src, syncThemes, log)

	var policyForVersion func(context.Context, int64) (*policy.Policy, error)
	if member != nil {
		policyForVersion = func(ctx context.Context, version int64) (*policy.Policy, error) {
			p, err := member.PolicyForVersion(ctx, version)
			switch {
			case errors.Is(err, cluster.ErrRemoved):
				return nil, auth.ErrUnauthorized
			case err != nil:
				return nil, auth.ErrPolicyUnavailable
			default:
				return p, nil
			}
		}
	}
	authn := auth.NewAuthenticator(src, ctrl, now, policyForVersion)
	login := auth.NewHandler(authn, pages, log, now, auth.HandlerConfig{ControlURLs: controlURLs, Join: join, Removed: removed, EndSession: endSession})
	fsvc := files.NewService(root)
	go createGrantedFolders(ctx, src, fsvc, log)
	fh := files.NewHandler(fsvc, pages, log, func() files.NodeInfo {
		return files.NodeInfo{ID: src.NodeID(), Name: rt.Name(), Control: ctrl != nil}
	})
	linkStore, err := links.Open(state("links.json"), now)
	if err != nil {
		return nil, err
	}
	a.closers = append(a.closers, func() { _ = linkStore.Flush() })
	lh := links.NewHandler(linkStore, fsvc, pages, src, rt.Addresses, log, now)
	go lh.Run(ctx)
	router = server.New(log, server.Deps{
		Login: login,
		Manage: manage.New(authn, rt, pages, log, version, controlURLs, manage.Themes{
			Registry: reg,
			GitHub:   &theme.GitHub{API: cfg.GitHubAPI, Codeload: cfg.GitHubCodeload, Client: &http.Client{Timeout: time.Minute}},
			Sync:     syncThemes,
		}, fsvc, client),
		Files:  fh,
		Links:  lh,
		DAV:    dav.NewHandler(fsvc, log),
		Health: health.Handler(version),
		Pages:  pages,
		Themes: reg.Handler(),
	}, cfg.AllowHTTP)
	a.Router = router
	rt.Start(ctx)
	if member != nil {
		memberCtx, stopMember := context.WithCancel(ctx)
		memberDone := make(chan struct{})
		go func() {
			defer close(memberDone)
			member.Run(memberCtx)
		}()
		a.closers = append(a.closers, func() {
			stopMember()
			<-memberDone
		})
	}
	if ctrl != nil {
		if err := ctrl.SetSelf(rt.Name(), rt.Addresses(), version); err != nil {
			return nil, err
		}
	}
	ok = true
	return a, nil
}

// Run serves until ctx ends, or until the node joins another cluster, which
// asks for a restart with the new identity.
func Run(parent context.Context, cfg config.Server, log *slog.Logger, version string, systemd bool) (restart bool, err error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	a, err := New(ctx, cfg, log, version)
	if errors.Is(err, ErrJoined) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	defer a.Close()

	srv := &http.Server{
		Handler:           a.Router,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return false, err
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	if systemd {
		defer health.StartLocal(version, log)()
	}
	log.Info("syncem serving", "version", version, "addr", cfg.Addr, "root", cfg.Root, "role", a.Role, "node", a.NodeID)

	select {
	case err := <-errc:
		return false, err
	case <-ctx.Done():
	case <-a.Restart:
		restart = true
	}
	log.Info("shutting down")
	shutdownCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return false, err
	}
	return restart, nil
}

func flushEvery(ctx context.Context, ctrl *control.Service, log *slog.Logger) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := ctrl.Flush(); err != nil {
				log.Warn("cannot save session times", "err", err)
			}
		}
	}
}

// followThemes loads the themes the control lists, again whenever the list
// changes, and retries a theme that could not be loaded.
func followThemes(ctx context.Context, src auth.Source, sync func() error, log *slog.Logger) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	seen, failed := int64(-1), 0
	for {
		if p := src.Policy(); p != nil && (p.Version != seen || failed > 0 && failed%15 == 0) {
			seen = p.Version
			if err := sync(); err != nil {
				if failed == 0 {
					log.Warn("cannot load an installed theme", "err", err)
				}
				failed++
			} else {
				failed = 0
			}
		} else if failed > 0 {
			failed++
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func themeRefs(p *policy.Policy) []theme.Ref {
	if p == nil {
		return nil
	}
	out := make([]theme.Ref, 0, len(p.Themes))
	for _, t := range p.Themes {
		out = append(out, theme.Ref{ID: t.ID, Hash: t.Hash})
	}
	return out
}

type closerFunc func() error

func (f closerFunc) Close() error { return f() }

// createGrantedFolders makes the folders granted on this node as grants
// arrive, so a granted folder is there to open and upload into.
func createGrantedFolders(ctx context.Context, src auth.Source, fsvc *files.Service, log *slog.Logger) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	seen := int64(-1)
	for {
		if p := src.Policy(); p != nil && p.Version != seen {
			seen = p.Version
			for _, g := range p.Grants {
				if g.NodeID != src.NodeID() || g.Path == "" || g.Path == "." {
					continue
				}
				if err := fsvc.Mkdir(ctx, g.Path); err != nil && !errors.Is(err, files.ErrExists) {
					log.Warn("cannot create a granted folder", "path", g.Path, "err", err)
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
