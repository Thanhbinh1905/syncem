// Package cli is the syncem command line client, shaped for agents: compact
// structured output, definitive empty states, next-step hints, --json and exit codes.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/Thanhbinh1905/syncem/internal/client"
	"github.com/Thanhbinh1905/syncem/internal/config"
)

// Exit codes.
const (
	ExitOK       = 0
	ExitError    = 1
	ExitUsage    = 2
	ExitAuth     = 3
	ExitNotFound = 4
)

// App runs one CLI invocation.
type App struct {
	Version    string
	Config     config.Client
	ConfigPath string
	HTTP       *http.Client
	Stdin      io.Reader
	Stdout     io.Writer
	Stderr     io.Writer
	Terminal   bool
	NoPrompt   bool
	// ReadPassword prompts without echo; nil when stdin is not a terminal.
	ReadPassword func(prompt string) (string, error)
	// Node is the machine named with --node; remote paths may also start with "name:".
	Node string
}

type command struct {
	name, usage, summary string
	run                  func(a *App, ctx context.Context, args []string, json bool) error
}

func (a *App) commands() []command {
	return []command{
		{"login", "login [<control-url|connect-link>] [--name <label>] [--with-token | --user <name> --password-stdin]", "sign in through a browser or save a token from stdin", (*App).login},
		{"logout", "logout", "revoke and forget the saved token", (*App).logout},
		{"ls", "ls [folder] [-q <text>] [--limit N]", "list a folder, newest first, or search names below it", (*App).ls},
		{"push", "push <file|folder|->... [--to <folder>] [--name <name>] [--overwrite]", "upload; an existing name gets \" (1)\" unless --overwrite", (*App).push},
		{"pull", "pull <path>... [-o <dir>|-] [--overwrite]", "download files or folders", (*App).pull},
		{"rm", "rm <path>...", "delete files or folders (missing paths are fine)", (*App).rm},
		{"mkdir", "mkdir <folder>", "create a folder and its parents", (*App).mkdir},
		{"mv", "mv <from> <to> [--overwrite]", "rename or move; a <to> ending in / moves into that folder", (*App).mv},
		{"url", "url <path>", "print the browser link", (*App).url},
		{"nodes", "nodes", "list the machines you can reach and how", (*App).nodes},
		{"share", "share <path> [--expires 1h|1d|7d|30d|never] [--limit N] [--password-stdin]", "make a public link anyone can download from, without an account", (*App).share},
		{"links", "links [--all]", "list your public links on the machine; --all lists everyone's, for admins", (*App).links},
		{"unshare", "unshare <link-id>", "revoke a public link", (*App).unshare},
		{"account", "account <command>", "change your password or manage your sessions", (*App).account},
		{"token", "token <command>", "create, list or revoke API and WebDAV tokens", (*App).tokens},
		{"admin", "admin <command>", "manage users, invites, sessions and devices", (*App).admin},
		{"access", "access <command>", "configure or check how a device is reached", (*App).access},
		{"theme", "theme <command>", "list, choose, install or remove web themes", (*App).themes},
		{"link-option", "link-option <user> <[machine:]folder> on|off", "admin: allow a user to make public links under one of their folders", (*App).linkOption},
	}
}

// usageError is reported with exit code 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

// Run executes args (without the program name) and returns the exit code.
func (a *App) Run(ctx context.Context, args []string) int {
	jsonOut := false
	a.Node = ""
	rest := args[:0:0]
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--json":
			jsonOut = true
		case arg == "--node" && i+1 < len(args):
			a.Node = args[i+1]
			i++
		case strings.HasPrefix(arg, "--node="):
			a.Node = strings.TrimPrefix(arg, "--node=")
		default:
			rest = append(rest, arg)
		}
	}
	if len(rest) == 0 {
		return a.report(a.home(ctx, jsonOut), jsonOut, "")
	}
	name := rest[0]
	switch name {
	case "axi":
		return a.axi(ctx, a.Stdin)
	case "-h", "--help", "help":
		a.usage(a.Stdout)
		return ExitOK
	case "-v", "--version", "version":
		fmt.Fprintln(a.Stdout, "syncem", a.Version)
		return ExitOK
	}
	for _, c := range a.commands() {
		if c.name == name {
			if !strings.HasSuffix(c.usage, " <command>") && len(rest) > 1 && (rest[1] == "-h" || rest[1] == "--help") {
				fmt.Fprintf(a.Stdout, "usage: syncem %s\n%s\n", c.usage, c.summary)
				return ExitOK
			}
			return a.report(c.run(a, ctx, rest[1:], jsonOut), jsonOut, c.usage)
		}
	}
	return a.report(usageError{fmt.Sprintf("unknown command %q", name)}, jsonOut, "")
}

func (a *App) usage(w io.Writer) {
	p := printer{w}
	fmt.Fprintln(w, "syncem: your files on your own machines, reachable from every device")
	rows := [][]string{
		{"serve [flags]", "run the server (see `syncem serve --help`)"},
		{"setup [flags]", "set up a host, join a cluster, or connect the CLI"},
		{"relay [flags]", "run a relay on a VPS for machines that cannot open a port"},
		{"update [--check | --rollback] [--yes]", "update this machine's installer-managed binary"},
	}
	for _, c := range a.commands() {
		rows = append(rows, []string{c.usage, c.summary})
	}
	p.table("commands", []string{"usage", "does"}, rows)
	p.kv("axi", "`syncem axi` reads one JSON request on stdin, e.g. {\"version\":1,\"op\":\"ops\"}, and writes one JSON envelope")
	p.kv("flags", "--json on any command prints JSON; --node <machine> runs it on another machine")
	p.kv("machines", "a remote path may start with a machine name, e.g. laptop:/Drop")
	p.kv("exit", "0 ok, 1 error, 2 usage, 3 not logged in, 4 not found")
	p.kv("env", "SYNCEM_SERVER, SYNCEM_TOKEN override "+a.ConfigPath)
}

func (a *App) report(err error, jsonOut bool, usage string) int {
	if err == nil {
		return ExitOK
	}
	code := ExitError
	var hints []string
	var ue usageError
	switch {
	case errors.As(err, &ue):
		code = ExitUsage
		if usage != "" {
			hints = append(hints, "Usage: syncem "+usage)
		} else {
			hints = append(hints, "Run `syncem --help` to list commands")
		}
	case errors.Is(err, client.ErrUnauthorized), errors.Is(err, errNotLoggedIn):
		code = ExitAuth
		hints = append(hints, "Run `syncem login <control-url>`, or set SYNCEM_SERVER and SYNCEM_TOKEN")
	case errors.Is(err, client.ErrNotFound):
		code = ExitNotFound
		hints = append(hints, "Run `syncem ls` to see what exists")
	case errors.Is(err, client.ErrForbidden), errors.Is(err, client.ErrQuota):
		hints = append(hints, "Ask an admin to change your folders or size limit on the Users page")
	}
	var he hintError
	if errors.As(err, &he) {
		hints = he.hints
	}
	if jsonOut {
		writeJSON(a.Stdout, map[string]any{"error": err.Error(), "exit": code, "help": hints})
		return code
	}
	p := printer{a.Stdout}
	p.kv("error", err.Error())
	p.help(hints...)
	return code
}

var errNotLoggedIn = errors.New("not logged in")

func (a *App) client(ctx context.Context) (*client.Client, error) {
	return a.configClient(ctx, a.Config)
}

// target returns a client for the machine the remote paths name ("laptop:/Drop")
// or --node names, and strips the machine prefix from the paths in place.
func (a *App) target(ctx context.Context, paths ...*string) (*client.Client, error) {
	c, err := a.client(ctx)
	if err != nil {
		return nil, err
	}
	name := a.Node
	for _, p := range paths {
		n, rest, ok := splitNode(*p)
		if !ok {
			continue
		}
		if name != "" && !strings.EqualFold(name, n) {
			return nil, usageError{"all remote paths of one command must be on the same machine"}
		}
		name, *p = n, rest
	}
	if name == "" {
		return c, nil
	}
	nc, _, err := c.ForNode(ctx, name)
	return nc, err
}

// splitNode splits "machine:path". A colon after a slash, or in a URL, is part of the path.
func splitNode(p string) (string, string, bool) {
	i := strings.IndexByte(p, ':')
	if i < 1 || strings.ContainsAny(p[:i], "/\\") || strings.HasPrefix(p[i:], "://") {
		return "", "", false
	}
	return p[:i], p[i+1:], true
}

type homeView struct {
	Version  string         `json:"cli_version"`
	Server   string         `json:"server,omitempty"`
	User     string         `json:"user,omitempty"`
	LoggedIn bool           `json:"logged_in"`
	Folders  int            `json:"root_folders"`
	Files    int            `json:"root_files"`
	Problem  string         `json:"problem,omitempty"`
	Commands []string       `json:"commands"`
	Scopes   []client.Scope `json:"scopes,omitempty"`
}

func (a *App) status(ctx context.Context) homeView {
	v := homeView{Version: a.Version, Server: a.Config.Server}
	for _, c := range a.commands() {
		v.Commands = append(v.Commands, c.name)
	}
	c, err := a.client(ctx)
	if err != nil {
		if !errors.Is(err, errNotLoggedIn) {
			v.Problem = err.Error()
		}
		return v
	}
	v.Server = c.Server()
	if v.User, v.Scopes, err = c.Whoami(ctx); err != nil {
		v.Problem = err.Error()
		return v
	}
	v.LoggedIn = true
	if entries, err := c.List(ctx, "", ""); err == nil {
		for _, e := range entries {
			if e.Dir {
				v.Folders++
			} else {
				v.Files++
			}
		}
	}
	return v
}

func (a *App) home(ctx context.Context, jsonOut bool) error {
	v := a.status(ctx)
	if jsonOut {
		writeJSON(a.Stdout, v)
		return nil
	}
	p := printer{a.Stdout}
	fmt.Fprintf(a.Stdout, "syncem %s: drop files between your devices\n", a.Version)
	switch {
	case v.LoggedIn:
		p.kv("server", v.Server)
		if v.User != "" {
			p.kv("user", v.User)
		}
		if len(v.Scopes) != 0 {
			rows := make([][]string, 0, len(v.Scopes))
			for _, s := range v.Scopes {
				folder := "/"
				if s.Path != "." {
					folder += s.Path
				}
				rows = append(rows, []string{s.NodeID, folder, s.Access})
			}
			p.table("scopes", []string{"node_id", "folder", "access"}, rows)
		} else {
			p.kv("root", plural(v.Folders, "folder", "folders")+", "+plural(v.Files, "file", "files"))
		}
		p.list("commands", v.Commands)
		if len(v.Scopes) != 0 {
			p.help("Run `syncem nodes` to list your machines, then `syncem ls machine:/folder` to open a folder")
		} else {
			p.help("Run `syncem push <file>` to send a file to the shared folder",
				"Run `syncem ls` to see what is there, newest first")
		}
	case v.Server != "":
		p.kv("server", v.Server)
		p.kv("status", "cannot use saved login: "+v.Problem)
		p.help("Run `syncem login " + v.Server + " --user <name>` to log in again")
	default:
		p.kv("status", "not logged in")
		p.list("commands", v.Commands)
		p.help("Run `syncem login <server-url> --user <name>` first",
			"Run `syncem --help` for all commands")
	}
	return nil
}

// parse handles flags placed before, between or after positional arguments.
func parse(fs *flag.FlagSet, args []string) ([]string, error) {
	fs.SetOutput(io.Discard)
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, usageError{err.Error()}
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}
