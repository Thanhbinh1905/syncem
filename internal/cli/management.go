package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/Thanhbinh1905/syncem/internal/client"
)

type managementResult = map[string]any

type managementTarget struct {
	*client.Client
	control client.Node
}

type managementAction func(context.Context, managementTarget, []string) (managementResult, error)

type managementCommand struct {
	path, parameters string
	run              managementAction
}

func (a *App) account(ctx context.Context, args []string, jsonOut bool) error {
	return a.runManagement(ctx, "account", args, jsonOut, true, []managementCommand{
		{"password", "[--password-stdin]", a.changePassword},
		{"sessions list", "", managementGet("api/me/sessions")},
		{"sessions end", "<session-id>", managementItem(http.MethodDelete, "api/me/sessions/", nil)},
	})
}

func (a *App) runManagement(ctx context.Context, group string, args []string, jsonOut, control bool, commands []managementCommand) error {
	if len(args) == 0 || slices.Contains(args, "--help") || slices.Contains(args, "-h") || args[0] == "help" {
		usage := make([]string, 0, len(commands))
		for _, cmd := range commands {
			usage = append(usage, strings.TrimSpace("syncem "+group+" "+cmd.path+" "+cmd.parameters))
		}
		if jsonOut {
			writeJSON(a.Stdout, managementResult{"commands": usage})
		} else {
			for _, line := range usage {
				fmt.Fprintln(a.Stdout, line)
			}
		}
		return nil
	}
	for _, cmd := range commands {
		path := strings.Fields(cmd.path)
		if len(args) < len(path) || !slices.Equal(args[:len(path)], path) {
			continue
		}
		target, err := a.managementTarget(ctx, control)
		if err != nil {
			return err
		}
		out, err := cmd.run(ctx, target, args[len(path):])
		if err != nil {
			var ue usageError
			if errors.As(err, &ue) {
				return usageError{ue.msg + "; use: " + strings.TrimSpace("syncem "+group+" "+cmd.path+" "+cmd.parameters)}
			}
			return err
		}
		if jsonOut {
			writeJSON(a.Stdout, out)
		} else {
			printManagement(a.Stdout, out)
		}
		return nil
	}
	return usageError{"unknown subcommand; run `syncem " + group + " help`"}
}

func (a *App) managementTarget(ctx context.Context, control bool) (managementTarget, error) {
	if !control {
		c, err := a.target(ctx)
		return managementTarget{Client: c}, err
	}
	if a.Node != "" {
		return managementTarget{}, usageError{"only `access` accepts --node for management commands"}
	}
	c, err := a.client(ctx)
	if err != nil {
		return managementTarget{}, err
	}
	c, n, err := c.ForControl(ctx)
	return managementTarget{Client: c, control: n}, err
}

func (c managementTarget) shareOrigin() string {
	for _, kind := range []string{"domain", "relay", "funnel", "tailscale", "extra", ""} {
		for _, addr := range c.control.Addrs {
			if addr.Kind != kind {
				continue
			}
			u, err := url.Parse(addr.URL)
			if err == nil && u.Host != "" && u.Scheme == "https" {
				return u.Scheme + "://" + u.Host
			}
		}
	}
	return strings.TrimSuffix(c.Server(), "/")
}

func managementGet(endpoint string) managementAction {
	return func(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
		if len(args) != 0 {
			return nil, usageError{"unexpected arguments"}
		}
		return c.Manage(ctx, http.MethodGet, endpoint, nil)
	}
}

func managementItem(method, endpoint string, body any) managementAction {
	return func(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
		if len(args) != 1 || args[0] == "" || args[0] == "." || args[0] == ".." || strings.HasPrefix(args[0], "--") {
			return nil, usageError{"give one ID"}
		}
		return c.Manage(ctx, method, endpoint+url.PathEscape(args[0]), body)
	}
}

func (a *App) changePassword(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	fs := flag.NewFlagSet("password", flag.ContinueOnError)
	fromStdin := fs.Bool("password-stdin", false, "")
	pos, err := parse(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 0 {
		return nil, usageError{"passwords must not be passed as arguments"}
	}
	secrets, err := a.readSecrets(*fromStdin, "--password-stdin", "Current password: ", "New password: ")
	if err != nil {
		return nil, err
	}
	if !*fromStdin {
		confirm, err := a.ReadPassword("Confirm new password: ")
		if err != nil {
			return nil, err
		}
		if confirm != secrets[1] {
			return nil, usageError{"passwords do not match"}
		}
	}
	return c.Manage(ctx, http.MethodPost, "api/me/password", managementResult{"old": secrets[0], "new": secrets[1]})
}

func (a *App) readSecrets(stdin bool, flag string, prompts ...string) ([]string, error) {
	out := make([]string, 0, len(prompts))
	scanner := bufio.NewScanner(a.Stdin)
	for _, prompt := range prompts {
		if !stdin {
			if a.ReadPassword == nil {
				return nil, usageError{"use " + flag + " to read from stdin without a terminal"}
			}
			value, err := a.ReadPassword(prompt)
			if err != nil {
				return nil, err
			}
			out = append(out, value)
			continue
		}
		if !scanner.Scan() {
			return nil, usageError{"expected one line per secret on stdin"}
		}
		out = append(out, scanner.Text())
	}
	return out, nil
}

func printManagement(w io.Writer, out managementResult) {
	p := printer{w}
	keys := make([]string, 0, len(out))
	for key := range out {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		switch v := out[key].(type) {
		case []any:
			if len(v) == 0 {
				p.kv(key, "none")
				continue
			}
			fmt.Fprintf(w, "%s[%d]:\n", key, len(v))
			for _, item := range v {
				b, _ := json.Marshal(item)
				fmt.Fprintf(w, "  %s\n", b)
			}
		case map[string]any:
			fmt.Fprintln(w, key+":")
			var nested strings.Builder
			printManagement(&nested, v)
			for line := range strings.SplitSeq(strings.TrimSuffix(nested.String(), "\n"), "\n") {
				fmt.Fprintln(w, "  "+line)
			}
		default:
			p.kv(key, fmt.Sprint(v))
		}
	}
}
