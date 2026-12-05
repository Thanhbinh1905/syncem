// Command syncem is a self-hosted file drop: `syncem serve` shares a folder over
// HTTP with a web UI, and the other subcommands are its client for scripts and agents.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/Thanhbinh1905/syncem/internal/auth"
	"github.com/Thanhbinh1905/syncem/internal/cli"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/files"
	"github.com/Thanhbinh1905/syncem/internal/server"
	"github.com/Thanhbinh1905/syncem/web"
)

// version is set at release time with -ldflags "-X main.version=v1.2.3".
var version = ""

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	args := os.Args[1:]
	if len(args) > 0 && args[0] == "serve" {
		if err := serve(ctx, args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "syncem serve:", err)
			os.Exit(1)
		}
		return
	}
	os.Exit(runCLI(ctx, args))
}

func runCLI(ctx context.Context, args []string) int {
	path := config.ClientPath(os.Getenv)
	cfg, err := config.LoadClient(path, os.Getenv)
	if err != nil {
		fmt.Println("error:", err)
		return cli.ExitError
	}
	app := &cli.App{
		Version:    buildVersion(),
		Config:     cfg,
		ConfigPath: path,
		HTTP: &http.Client{
			// The client reads redirects itself: a 301 means "this is a folder".
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		Stdin:  os.Stdin,
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	}
	if term.IsTerminal(int(os.Stdin.Fd())) {
		app.ReadPassword = func(prompt string) (string, error) {
			fmt.Fprint(os.Stderr, prompt)
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Fprintln(os.Stderr)
			return string(b), err
		}
	}
	return app.Run(ctx, args)
}

func serve(ctx context.Context, args []string) error {
	cfg, err := config.LoadServer(args, os.Getenv, os.Stderr)
	if err != nil {
		return err
	}
	level := slog.LevelInfo
	if cfg.Debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	if err := os.MkdirAll(cfg.Root, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(cfg.Root)
	if err != nil {
		return err
	}
	defer root.Close()

	secret := []byte(cfg.Secret)
	if len(secret) == 0 {
		if secret, err = loadOrCreateSecret(filepath.Join(cfg.StateDir, "secret")); err != nil {
			return fmt.Errorf("signing secret: %w", err)
		}
	}
	pages, err := web.NewPages()
	if err != nil {
		return err
	}

	user, password := cfg.User, cfg.Password
	if cfg.NoAuth {
		user, password = "", ""
		log.Warn("login is disabled: anyone who can reach the port can read and write files")
	}
	now := time.Now
	authSvc := auth.NewService(user, password, secret, now)
	login := auth.NewHandler(authSvc, pages, log, now)
	fh := files.NewHandler(files.NewService(root), pages, log, cfg.PublicURL, authSvc.Enabled())

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           server.New(log, login, fh, pages),
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("syncem serving", "version", buildVersion(), "addr", cfg.Addr, "root", cfg.Root, "auth", authSvc.Enabled())

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// loadOrCreateSecret keeps the token signing secret across restarts. Deleting
// the file, like changing the password, signs everyone out and revokes every CLI token.
func loadOrCreateSecret(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err == nil && len(strings.TrimSpace(string(b))) >= 32 {
		return []byte(strings.TrimSpace(string(b))), nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	secret := hex.EncodeToString(raw)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(secret+"\n"), 0o600); err != nil {
		return nil, err
	}
	return []byte(secret), nil
}

func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
