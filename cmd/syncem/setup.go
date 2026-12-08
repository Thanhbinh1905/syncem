package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/term"

	"github.com/Thanhbinh1905/syncem/internal/cli"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/setup"
)

func runSetup(ctx context.Context, args []string) error {
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(binary); err == nil {
		binary = resolved
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	lang := "en"
	locale := cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"))
	if locale == "vi" || strings.HasPrefix(locale, "vi_") || strings.HasPrefix(locale, "vi.") {
		lang = "vi"
	}
	cfg, _ := config.LoadClient(config.ClientPath(os.Getenv), os.Getenv)
	return (setup.Runner{
		Input: os.Stdin, Output: os.Stdout, Home: home, Hostname: host, Binary: binary, Version: buildVersion(),
		Terminal: term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())),
		CI:       os.Getenv("CI") != "", NoColor: os.Getenv("NO_COLOR") != "", Lang: lang,
		SudoUser: os.Getenv("SUDO_USER"), SavedServer: cmp.Or(cfg.ServerOverride, cfg.Server),
		Login: func(ctx context.Context, login setup.Login) error { return setupLogin(ctx, binary, login) },
	}).Run(ctx, args)
}

func setupLogin(ctx context.Context, binary string, login setup.Login) error {
	args := []string{"login", login.Server}
	if login.User != "" {
		args = append(args, "--user", login.User, "--password-stdin")
	}
	if login.RunAs != "" {
		args = append(args, "--json")
		cmd := exec.CommandContext(ctx, "runuser", append([]string{"-u", login.RunAs, "--", binary}, args...)...)
		cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin"}
		cmd.Stdin = strings.NewReader(login.Password + "\n")
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			var reply struct{ Error string }
			if json.Unmarshal(out, &reply) == nil && reply.Error != "" {
				return errors.New(reply.Error)
			}
		}
		return err
	}
	a, err := newCLI()
	if err != nil {
		return err
	}
	a.Terminal = a.Terminal && !login.Plain && !login.NonInteractive
	a.NoPrompt = login.NonInteractive
	if login.User != "" {
		a.Stdin = strings.NewReader(login.Password + "\n")
		a.HTTP.Transport = &http.Transport{}
		defer a.HTTP.CloseIdleConnections()
		return a.SignIn(ctx, args[1:])
	}
	if a.Run(ctx, args) != cli.ExitOK {
		return errors.New("login failed")
	}
	return nil
}
