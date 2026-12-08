// Command syncem shares folders between people and machines: `syncem serve` runs
// a node with its web UI, `syncem relay` forwards encrypted connections to nodes
// behind NAT, and the other subcommands are the client for scripts and agents.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"

	"golang.org/x/term"

	"github.com/Thanhbinh1905/syncem/internal/app"
	"github.com/Thanhbinh1905/syncem/internal/cli"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/health"
	"github.com/Thanhbinh1905/syncem/internal/relay"
	"github.com/Thanhbinh1905/syncem/internal/release"
)

// version is set at release time with -ldflags "-X main.version=v1.2.3".
var version = ""

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	args := os.Args[1:]
	if len(args) == 2 && args[0] == "version" && args[1] == "--release-key" {
		fmt.Println(release.PublicKey())
		return
	}
	if len(args) > 0 && args[0] == "update" {
		interactive := os.Getenv("CI") == "" && term.IsTerminal(int(os.Stdin.Fd()))
		if err := runUpdate(ctx, args[1:], os.Stdin, os.Stdout, interactive); err != nil {
			fmt.Fprintf(os.Stderr, "syncem update: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if len(args) > 0 && (args[0] == "serve" || args[0] == "relay" || args[0] == "setup") {
		run := serve
		switch args[0] {
		case "relay":
			run = relayMain
		case "setup":
			run = runSetup
		}
		if err := run(ctx, args[1:]); err != nil {
			fmt.Fprintf(os.Stderr, "syncem %s: %v\n", args[0], err)
			os.Exit(1)
		}
		return
	}
	os.Exit(runCLI(ctx, args))
}

func runCLI(ctx context.Context, args []string) int {
	app, err := newCLI()
	if err != nil {
		fmt.Println("error:", err)
		return cli.ExitError
	}
	return app.Run(ctx, args)
}

func newCLI() (*cli.App, error) {
	path := config.ClientPath(os.Getenv)
	cfg, err := config.LoadClient(path, os.Getenv)
	if err != nil {
		return nil, err
	}
	app := &cli.App{
		Version:    buildVersion(),
		Config:     cfg,
		ConfigPath: path,
		HTTP: &http.Client{
			// The client reads redirects itself: a 301 means "this is a folder".
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		Stdin:    os.Stdin,
		Stdout:   os.Stdout,
		Stderr:   os.Stderr,
		Terminal: term.IsTerminal(int(os.Stderr.Fd())),
	}
	if term.IsTerminal(int(os.Stdin.Fd())) {
		app.ReadPassword = func(prompt string) (string, error) {
			fmt.Fprint(os.Stderr, prompt)
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Fprintln(os.Stderr)
			return string(b), err
		}
	}
	return app, nil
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
	for {
		restart, err := app.Run(ctx, cfg, log, buildVersion(), os.Getenv("INVOCATION_ID") != "")
		if err != nil || !restart || ctx.Err() != nil {
			return err
		}
		log.Info("restarting with the new role")
	}
}

// relayMain runs `syncem relay`.
func relayMain(ctx context.Context, args []string) error {
	cfg, err := config.LoadRelay(args, os.Getenv, os.Stderr)
	if err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	srv, err := relay.NewServer(cfg.StateDir, cfg.Host, log)
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return err
	}
	defer l.Close()
	code := srv.Pairing().Encode()
	if err := control.WriteFileAtomic(filepath.Join(cfg.StateDir, "pairing-code"), []byte(code+"\n")); err != nil {
		return err
	}
	log.Info("syncem relay listening", "addr", cfg.Addr, "public", cfg.Host)
	fmt.Fprintln(os.Stderr, "pairing code (paste it on a machine's Access page):\n"+code)
	if os.Getenv("INVOCATION_ID") != "" {
		defer health.StartLocal(buildVersion(), log)()
	}
	return srv.Serve(ctx, l)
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
