package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/skip2/go-qrcode"

	"github.com/Thanhbinh1905/syncem/internal/client"
	"github.com/Thanhbinh1905/syncem/internal/config"
	"github.com/Thanhbinh1905/syncem/internal/token"
)

func (a *App) login(ctx context.Context, args []string, jsonOut bool) error {
	if err := a.signIn(ctx, args, jsonOut); err != nil {
		return err
	}
	saved := a.Config
	if jsonOut {
		writeJSON(a.Stdout, map[string]string{"server": saved.Server, "user": saved.User, "config": a.ConfigPath})
		return nil
	}
	p := printer{a.Stdout}
	p.kv("logged_in", saved.User+" @ "+saved.Server)
	p.kv("config", a.ConfigPath)
	p.help("Run `syncem ls` to list the shared folder")
	return nil
}

// SignIn saves a login without printing a command result.
func (a *App) SignIn(ctx context.Context, args []string) error {
	return a.signIn(ctx, args, false)
}

func (a *App) signIn(ctx context.Context, args []string, jsonOut bool) error {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	user := fs.String("user", a.Config.User, "account name for --password-stdin")
	name := fs.String("name", "", "device or token label")
	password := fs.Bool("password-stdin", false, "read the account password from stdin")
	withToken := fs.Bool("with-token", false, "read an existing token from stdin")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	server := a.Config.Server
	if a.Config.ServerOverride != "" {
		server = a.Config.ServerOverride
	}
	if len(pos) == 1 {
		server = pos[0]
	}
	if server == "" || len(pos) > 1 {
		return usageError{"give the control URL or copy the Connect link from Account"}
	}
	if *password && *withToken {
		return usageError{"use either --password-stdin or --with-token"}
	}
	server = strings.TrimSuffix(strings.TrimRight(server, "/"), "/__syncem/connect")
	c, err := client.New(server, "", a.HTTP)
	if err != nil {
		return err
	}
	previous, err := config.LoadClient(a.ConfigPath, func(string) string { return "" })
	if err != nil {
		return err
	}
	id, err := c.Identity(ctx)
	if err != nil {
		return err
	}
	var secret string
	var explicitUser bool
	fs.Visit(func(f *flag.Flag) { explicitUser = explicitUser || f.Name == "user" })
	issued := !*withToken
	switch {
	case *withToken:
		secret, err = readLoginLine(a.Stdin)
		secret = strings.TrimSpace(secret)
		if err == nil {
			claims, claimErr := token.ReadClaims(secret)
			if claimErr != nil || claims.Cluster != id.Cluster || claims.Kind != "api" {
				return usageError{"give an API token for this cluster via stdin"}
			}
		}
	case *password || explicitUser:
		if *user == "" {
			return usageError{"give the account name with --user <name>"}
		}
		var line string
		switch {
		case *password:
			line, err = readLoginLine(a.Stdin)
		case a.ReadPassword != nil:
			line, err = a.ReadPassword("Password for " + *user + ": ")
		default:
			return usageError{"pipe the password with --password-stdin"}
		}
		if err == nil && id.Control != "" && id.Node != id.Control {
			c, err = a.findControl(ctx, id)
		}
		if err == nil {
			pwCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			secret, err = c.LoginNamed(pwCtx, *user, line, *name)
			cancel()
		}
	default:
		if id.Control != "" && id.Node != id.Control {
			if a.NoPrompt {
				return usageError{"set --server to the control address or Connect link, not a member address"}
			}
			c, err = a.confirmControl(ctx, id)
			if err != nil {
				return err
			}
		}
		secret, err = a.deviceLogin(ctx, c, *name, jsonOut)
	}
	if err != nil {
		return err
	}
	loggedIn, err := client.New(c.Server(), secret, a.HTTP)
	if err != nil {
		return err
	}
	saved, err := a.saveLogin(ctx, loggedIn, secret, id.Cluster)
	if err != nil {
		if issued {
			if revokeErr := a.revoke(ctx, config.Client{Server: c.Server(), Token: secret, ClusterID: id.Cluster, Controls: id.ControlURLs}); revokeErr != nil {
				fmt.Fprintln(a.Stderr, "Warning: could not revoke the new token. Revoke it from Account.")
			}
		}
		return err
	}
	a.Config = saved
	if previous.Token != "" && previous.Token != secret {
		if err := a.revoke(ctx, previous); err != nil {
			fmt.Fprintln(a.Stderr, "Warning: could not revoke the previous token. Revoke it from Account.")
		}
	}
	return nil
}

func readLoginLine(r io.Reader) (string, error) {
	if r == nil {
		return "", errors.New("nothing to read from stdin")
	}
	line, err := bufio.NewReader(io.LimitReader(r, 8193)).ReadString('\n')
	if (err != nil && !errors.Is(err, io.EOF)) || line == "" || len(line) > 8192 {
		return "", errors.New("could not read a line from stdin")
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (a *App) confirmControl(ctx context.Context, id client.Identity) (*client.Client, error) {
	c, err := a.findControl(ctx, id)
	if err != nil {
		return nil, err
	}
	fmt.Fprintf(a.Stderr, "This is a member node. Sign in on its control at %s? [y/N] ", c.Server())
	answer, _ := readLoginLine(a.Stdin)
	if !strings.EqualFold(strings.TrimSpace(answer), "y") && !strings.EqualFold(strings.TrimSpace(answer), "yes") {
		return nil, fmt.Errorf("not confirmed; to sign in, run syncem login %s", c.Server())
	}
	return c, nil
}

func (a *App) findControl(ctx context.Context, id client.Identity) (*client.Client, error) {
	for _, address := range id.ControlURLs {
		c, err := client.New(address, "", a.HTTP)
		if err != nil {
			continue
		}
		found, err := c.Identity(ctx)
		if err != nil || found.Node != id.Control || found.Cluster != id.Cluster {
			continue
		}
		return c, nil
	}
	return nil, errors.New("cannot reach this member's control; use the Connect link from Account")
}

func (a *App) deviceLogin(ctx context.Context, c *client.Client, name string, jsonOut bool) (string, error) {
	if name == "" {
		host, _ := os.Hostname()
		name = "CLI on " + host
	}
	start, err := c.StartDevice(ctx, name)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(start.ExpiresIn)*time.Second)
	defer cancel()
	fmt.Fprintf(a.Stderr, "\nSign in on %s\nCode: %s\n\n", start.URL, start.UserCode)
	if a.Terminal && !jsonOut {
		link := start.CompleteURL
		if link == "" {
			link = start.URL
		}
		if qr, err := qrcode.New(link, qrcode.Medium); err == nil {
			if os.Getenv("NO_COLOR") != "" {
				fmt.Fprintln(a.Stderr, qr.ToSmallString(false))
			} else {
				for line := range strings.SplitSeq(strings.TrimRight(qr.ToSmallString(true), "\n"), "\n") {
					fmt.Fprintf(a.Stderr, "\x1b[30;107m%s\x1b[0m\n", line)
				}
				fmt.Fprintln(a.Stderr)
			}
		}
	}
	fmt.Fprintln(a.Stderr, "Approve only if the browser shows this code. Waiting for approval...")
	interval := time.Duration(start.Interval) * time.Second
	for {
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return "", &client.DeviceError{Code: "expired_token"}
			}
			return "", ctx.Err()
		case <-timer.C:
		}
		result, err := c.PollDevice(ctx, start.Code)
		if err == nil {
			return result, nil
		}
		var problem *client.DeviceError
		var network net.Error
		switch {
		case errors.As(err, &problem) && problem.Code == "authorization_pending":
		case errors.As(err, &problem) && problem.Code == "slow_down":
			interval = max(interval+5*time.Second, problem.RetryAfter)
		case errors.As(err, &network) && network.Timeout():
			interval *= 2
		default:
			return "", err
		}
	}
}

func (a *App) saveLogin(ctx context.Context, c *client.Client, secret, cluster string) (config.Client, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	account, err := c.Account(ctx)
	if err != nil {
		return config.Client{}, err
	}
	controls, err := c.Controls(ctx)
	if err != nil {
		return config.Client{}, err
	}
	saved := config.Client{Server: c.Server(), Token: secret, User: account.Name, Controls: controls, ClusterID: cluster, Expires: account.Expires}
	if err := config.SaveClient(a.ConfigPath, saved); err != nil {
		return config.Client{}, fmt.Errorf("save login: %w", err)
	}
	return saved, nil
}

func (a *App) logout(ctx context.Context, args []string, jsonOut bool) error {
	if len(args) != 0 {
		return usageError{"logout takes no arguments"}
	}
	saved, err := config.LoadClient(a.ConfigPath, func(string) string { return "" })
	if err != nil {
		return err
	}
	if saved.Token != "" {
		saved.ServerOverride = a.Config.ServerOverride
		if err := a.revoke(ctx, saved); err != nil {
			return fmt.Errorf("could not revoke the saved token; login kept: %w", err)
		}
		saved.Token, saved.User, saved.Expires = "", "", 0
		if err := config.SaveClient(a.ConfigPath, saved); err != nil {
			return err
		}
	}
	a.Config = saved
	if jsonOut {
		writeJSON(a.Stdout, map[string]bool{"logged_out": true})
		return nil
	}
	printer{a.Stdout}.kv("logged_out", saved.Server)
	return nil
}

func (a *App) revoke(ctx context.Context, cfg config.Client) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	c, err := a.configClient(ctx, cfg)
	if err != nil {
		return err
	}
	return c.RevokeToken(ctx)
}

func (a *App) configClient(ctx context.Context, cfg config.Client) (*client.Client, error) {
	if cfg.Server == "" {
		return nil, errNotLoggedIn
	}
	if cfg.Token == "" || (cfg.ServerOverride == "" && len(cfg.Controls) == 0 && cfg.ClusterID == "") {
		return client.New(cfg.Server, cfg.Token, a.HTTP)
	}
	cluster := cfg.ClusterID
	if cluster == "" {
		claims, err := token.ReadClaims(cfg.Token)
		if err != nil || claims.Cluster == "" {
			return nil, errors.New("cannot verify the cluster of the saved token; run syncem login again")
		}
		cluster = claims.Cluster
	}
	addresses := append([]string{cfg.Server}, cfg.Controls...)
	if cfg.ServerOverride != "" {
		addresses = append([]string{cfg.ServerOverride}, addresses...)
	}
	seen := make([]string, 0, len(addresses))
	for _, address := range addresses {
		probe, err := client.New(address, "", a.HTTP)
		if err != nil || slices.Contains(seen, probe.Server()) {
			continue
		}
		seen = append(seen, probe.Server())
		id, err := probe.Identity(ctx)
		if err == nil && id.Cluster == cluster {
			return client.New(probe.Server(), cfg.Token, a.HTTP)
		}
		if address == cfg.ServerOverride {
			fmt.Fprintln(a.Stderr, "Ignoring SYNCEM_SERVER: it did not report the saved token's cluster.")
		}
	}
	return nil, errors.New("cannot reach the saved syncem cluster")
}
