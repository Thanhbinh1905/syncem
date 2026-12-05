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
	// ReadPassword prompts without echo; nil when stdin is not a terminal.
	ReadPassword func(prompt string) (string, error)
}

type command struct {
	name, usage, summary string
	run                  func(a *App, ctx context.Context, args []string, json bool) error
}

func (a *App) commands() []command {
	return []command{
		{"login", "login <server-url> --user <name> [--password-stdin]", "save a token for the server", (*App).login},
		{"logout", "logout", "forget the saved token", (*App).logout},
		{"ls", "ls [folder] [-q <text>] [--limit N]", "list a folder, newest first, or search names below it", (*App).ls},
		{"push", "push <file|folder|->... [--to <folder>] [--name <name>] [--overwrite]", "upload; an existing name gets \" (1)\" unless --overwrite", (*App).push},
		{"pull", "pull <path>... [-o <dir>|-] [--overwrite]", "download files or folders", (*App).pull},
		{"rm", "rm <path>...", "delete files or folders (missing paths are fine)", (*App).rm},
		{"mkdir", "mkdir <folder>", "create a folder and its parents", (*App).mkdir},
		{"mv", "mv <from> <to> [--overwrite]", "rename or move; a <to> ending in / moves into that folder", (*App).mv},
		{"url", "url <path>", "print the browser link", (*App).url},
	}
}

// usageError is reported with exit code 2.
type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

// Run executes args (without the program name) and returns the exit code.
func (a *App) Run(ctx context.Context, args []string) int {
	jsonOut := false
	rest := args[:0:0]
	for _, arg := range args {
		if arg == "--json" {
			jsonOut = true
			continue
		}
		rest = append(rest, arg)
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
			if len(rest) > 1 && (rest[1] == "-h" || rest[1] == "--help") {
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
	fmt.Fprintln(w, "syncem: drop files between your devices through one self-hosted folder")
	rows := [][]string{{"serve [flags]", "run the server (see `syncem serve --help`)"}}
	for _, c := range a.commands() {
		rows = append(rows, []string{c.usage, c.summary})
	}
	p.table("commands", []string{"usage", "does"}, rows)
	p.kv("axi", "`syncem axi` reads one JSON request on stdin, e.g. {\"version\":1,\"op\":\"ops\"}, and writes one JSON envelope")
	p.kv("flags", "--json on any command prints JSON")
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
		hints = append(hints, "Run `syncem login <server-url> --user <name>`, or set SYNCEM_SERVER and SYNCEM_TOKEN")
	case errors.Is(err, client.ErrNotFound):
		code = ExitNotFound
		hints = append(hints, "Run `syncem ls` to see what exists")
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

func (a *App) client() (*client.Client, error) {
	if a.Config.Server == "" {
		return nil, errNotLoggedIn
	}
	return client.New(a.Config.Server, a.Config.Token, a.HTTP)
}

type homeView struct {
	Version  string   `json:"cli_version"`
	Server   string   `json:"server,omitempty"`
	User     string   `json:"user,omitempty"`
	LoggedIn bool     `json:"logged_in"`
	Folders  int      `json:"root_folders"`
	Files    int      `json:"root_files"`
	Problem  string   `json:"problem,omitempty"`
	Commands []string `json:"commands"`
}

func (a *App) status(ctx context.Context) homeView {
	v := homeView{Version: a.Version, Server: a.Config.Server}
	for _, c := range a.commands() {
		v.Commands = append(v.Commands, c.name)
	}
	c, err := a.client()
	if err != nil {
		return v
	}
	if v.User, err = c.Whoami(ctx); err != nil {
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
		p.kv("root", plural(v.Folders, "folder", "folders")+", "+plural(v.Files, "file", "files"))
		p.list("commands", v.Commands)
		p.help("Run `syncem push <file>` to send a file to the shared folder",
			"Run `syncem ls` to see what is there, newest first")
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
