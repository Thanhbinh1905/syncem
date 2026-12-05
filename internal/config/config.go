// Package config holds the typed configuration of the server and the CLI client.
package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Server configures `syncem serve`.
type Server struct {
	Addr      string
	Root      string
	StateDir  string
	User      string
	Password  string
	Secret    string
	PublicURL string
	NoAuth    bool
	Debug     bool
}

// LoadServer reads flags first, then SYNCEM_* environment variables, then defaults.
func LoadServer(args []string, getenv func(string) string, stderr io.Writer) (Server, error) {
	home := getenv("HOME")
	stateDefault := getenv("STATE_DIRECTORY") // set by systemd StateDirectory=
	if stateDefault == "" {
		stateDefault = filepath.Join(home, ".local", "state", "syncem")
	}
	env := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}

	var c Server
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.Addr, "addr", env("SYNCEM_ADDR", ":5000"), "listen address (SYNCEM_ADDR)")
	fs.StringVar(&c.Root, "root", env("SYNCEM_ROOT", filepath.Join(home, "syncem")), "folder to share (SYNCEM_ROOT)")
	fs.StringVar(&c.StateDir, "state-dir", env("SYNCEM_STATE_DIR", stateDefault), "where the signing secret is kept (SYNCEM_STATE_DIR)")
	fs.StringVar(&c.User, "user", getenv("SYNCEM_USER"), "login name (SYNCEM_USER)")
	fs.StringVar(&c.PublicURL, "public-url", getenv("SYNCEM_PUBLIC_URL"), "HTTPS URL that tailnet browsers are sent to, e.g. https://host.tailnet.ts.net (SYNCEM_PUBLIC_URL)")
	fs.BoolVar(&c.NoAuth, "no-auth", getenv("SYNCEM_NO_AUTH") == "1", "disable login (SYNCEM_NO_AUTH=1)")
	fs.BoolVar(&c.Debug, "debug", getenv("SYNCEM_DEBUG") == "1", "log every request (SYNCEM_DEBUG=1)")
	passFile := fs.String("password-file", getenv("SYNCEM_PASSWORD_FILE"), "file holding the password (SYNCEM_PASSWORD_FILE); SYNCEM_PASSWORD also works")
	if err := fs.Parse(args); err != nil {
		return Server{}, err
	}
	if fs.NArg() > 0 {
		return Server{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	c.Password = getenv("SYNCEM_PASSWORD")
	if *passFile != "" {
		b, err := os.ReadFile(*passFile)
		if err != nil {
			return Server{}, fmt.Errorf("read password file: %w", err)
		}
		c.Password = strings.TrimSpace(string(b))
	}
	c.Secret = getenv("SYNCEM_SECRET")
	c.PublicURL = strings.TrimRight(c.PublicURL, "/")

	if !c.NoAuth && (c.User == "" || c.Password == "") {
		return Server{}, errors.New("set SYNCEM_USER and SYNCEM_PASSWORD (or --no-auth)")
	}
	if c.Secret != "" && len(c.Secret) < 32 {
		return Server{}, errors.New("SYNCEM_SECRET must be at least 32 characters")
	}
	return c, nil
}

// Client is the CLI's saved login.
type Client struct {
	Server string
	Token  string
	User   string
}

type clientFile struct {
	Server string `json:"server"`
	Token  string `json:"token"`
	User   string `json:"user,omitempty"`
}

// ClientPath is where the CLI keeps its login.
func ClientPath(getenv func(string) string) string {
	if p := getenv("SYNCEM_CONFIG"); p != "" {
		return p
	}
	dir := getenv("XDG_CONFIG_HOME")
	if dir == "" {
		dir = filepath.Join(getenv("HOME"), ".config")
	}
	return filepath.Join(dir, "syncem", "config.json")
}

// LoadClient reads the saved login; SYNCEM_SERVER and SYNCEM_TOKEN override it.
func LoadClient(path string, getenv func(string) string) (Client, error) {
	var f clientFile
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return Client{}, err
	default:
		if err := json.Unmarshal(b, &f); err != nil {
			return Client{}, fmt.Errorf("parse %s: %w", path, err)
		}
	}
	c := Client(f)
	if v := getenv("SYNCEM_SERVER"); v != "" {
		c.Server = v
	}
	if v := getenv("SYNCEM_TOKEN"); v != "" {
		c.Token = v
	}
	c.Server = strings.TrimRight(c.Server, "/")
	return c, nil
}

// SaveClient writes the login with owner-only permissions.
func SaveClient(path string, c Client) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(clientFile(c), "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
