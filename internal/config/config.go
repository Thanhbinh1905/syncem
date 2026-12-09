// Package config holds the typed configuration of the server and the CLI client.
package config

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
)

const SystemServerEnvFile = "/etc/syncem/syncem.env"

// Server configures `syncem serve`.
type Server struct {
	Addr           string
	Name           string
	RelayName      string
	Root           string
	StateDir       string
	User           string // with Password, imported as the first admin on a fresh install
	Password       string
	AllowHTTP      bool
	ACMEDirectory  string
	CAFile         string
	GitHubAPI      string // where themes are looked up, for testing
	GitHubCodeload string // where theme archives are downloaded, for testing
	ThemeDir       string // a theme folder served as "local", for its author
	Join           string
	Advertise      []string
	Debug          bool

	LegacyPasswordEnvFile string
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
	fs.StringVar(&c.Addr, "addr", env("SYNCEM_ADDR", "127.0.0.1:7460"), "plain HTTP listen address, served to loopback and Tailscale only (SYNCEM_ADDR)")
	fs.StringVar(&c.Root, "root", env("SYNCEM_ROOT", filepath.Join(home, "syncem")), "folder to share (SYNCEM_ROOT)")
	c.Name = getenv("SYNCEM_NAME")
	c.RelayName = getenv("SYNCEM_RELAY_NAME")
	fs.StringVar(&c.StateDir, "state-dir", env("SYNCEM_STATE_DIR", stateDefault), "accounts, keys and certificates (SYNCEM_STATE_DIR)")
	fs.BoolVar(&c.AllowHTTP, "allow-http", getenv("SYNCEM_ALLOW_HTTP") == "1", "accept plain HTTP from any address, behind your own TLS proxy (SYNCEM_ALLOW_HTTP=1)")
	fs.StringVar(&c.ACMEDirectory, "acme-directory", getenv("SYNCEM_ACME_DIRECTORY"), "ACME server URL, Let's Encrypt by default (SYNCEM_ACME_DIRECTORY)")
	fs.StringVar(&c.GitHubAPI, "github-api", env("SYNCEM_GITHUB_API", "https://api.github.com"), "GitHub API URL for installing themes, for testing (SYNCEM_GITHUB_API)")
	fs.StringVar(&c.GitHubCodeload, "github-codeload", env("SYNCEM_GITHUB_CODELOAD", "https://codeload.github.com"), "GitHub archive URL for installing themes, for testing (SYNCEM_GITHUB_CODELOAD)")
	fs.StringVar(&c.ThemeDir, "theme-dir", getenv("SYNCEM_THEME_DIR"), "theme folder to try out: served as the theme \"local\" and reloaded when it changes (SYNCEM_THEME_DIR)")
	fs.StringVar(&c.CAFile, "ca-file", getenv("SYNCEM_CA_FILE"), "extra CA certificates to trust, PEM (SYNCEM_CA_FILE)")
	fs.StringVar(&c.Join, "join", getenv("SYNCEM_JOIN"), "join code used on the first start (SYNCEM_JOIN)")
	fs.BoolVar(&c.Debug, "debug", getenv("SYNCEM_DEBUG") == "1", "log every request (SYNCEM_DEBUG=1)")
	advertise := fs.String("advertise", getenv("SYNCEM_ADVERTISE"), "other URLs this machine is reachable at, comma separated (SYNCEM_ADVERTISE)")
	passFile := fs.String("password-file", getenv("SYNCEM_PASSWORD_FILE"), "file holding the first admin's password (SYNCEM_PASSWORD_FILE)")
	if err := fs.Parse(args); err != nil {
		return Server{}, err
	}
	if fs.NArg() > 0 {
		return Server{}, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if getenv("SYNCEM_NO_AUTH") == "1" {
		return Server{}, errors.New("SYNCEM_NO_AUTH was removed in syncem 2: every request needs an account")
	}

	c.User = getenv("SYNCEM_USER")
	c.Password = getenv("SYNCEM_PASSWORD")
	if c.Password != "" {
		c.LegacyPasswordEnvFile = filepath.Join(home, ".config", "syncem", "server.env")
		if stateDefault == "/var/lib/syncem" {
			c.LegacyPasswordEnvFile = SystemServerEnvFile
		}
	}
	if *passFile != "" {
		b, err := os.ReadFile(*passFile)
		if err != nil {
			return Server{}, fmt.Errorf("read password file: %w", err)
		}
		c.Password = strings.TrimSpace(string(b))
	}
	// SYNCEM_PUBLIC_URL from syncem 1 is one more address to advertise.
	for _, u := range append(strings.Split(*advertise, ","), getenv("SYNCEM_PUBLIC_URL")) {
		if u = strings.TrimRight(strings.TrimSpace(u), "/"); u != "" {
			c.Advertise = append(c.Advertise, u)
		}
	}
	return c, nil
}

// Relay configures `syncem relay`.
type Relay struct {
	Addr     string
	Host     string // host:port nodes dial, written into the pairing code
	StateDir string
}

// LoadRelay reads the relay's flags and environment.
func LoadRelay(args []string, getenv func(string) string, stderr io.Writer) (Relay, error) {
	home := getenv("HOME")
	stateDefault := getenv("STATE_DIRECTORY")
	if stateDefault == "" {
		stateDefault = filepath.Join(home, ".local", "state", "syncem-relay")
	}
	env := func(key, def string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return def
	}
	var c Relay
	fs := flag.NewFlagSet("relay", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.Addr, "addr", env("SYNCEM_RELAY_ADDR", ":443"), "listen address (SYNCEM_RELAY_ADDR)")
	fs.StringVar(&c.Host, "host", getenv("SYNCEM_RELAY_HOST"), "this machine's public host name or IP, for the pairing code (SYNCEM_RELAY_HOST)")
	fs.StringVar(&c.StateDir, "state-dir", env("SYNCEM_STATE_DIR", stateDefault), "certificate, secret and claims (SYNCEM_STATE_DIR)")
	if err := fs.Parse(args); err != nil {
		return Relay{}, err
	}
	if c.Host == "" {
		return Relay{}, errors.New("set SYNCEM_RELAY_HOST to this machine's public host name or IP")
	}
	if _, _, err := net.SplitHostPort(c.Host); err != nil {
		_, port, err := net.SplitHostPort(c.Addr)
		if err != nil {
			return Relay{}, fmt.Errorf("bad listen address %q", c.Addr)
		}
		c.Host = net.JoinHostPort(c.Host, port)
	}
	return c, nil
}

// Client is the CLI's saved login.
type Client struct {
	Server    string   `json:"server"`
	Token     string   `json:"token"`
	User      string   `json:"user,omitempty"`
	Controls  []string `json:"controls,omitempty"`
	ClusterID string   `json:"cluster_id,omitempty"`
	Expires   int64    `json:"expires,omitempty"`

	ServerOverride string `json:"-"`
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
	var c Client
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return Client{}, err
	default:
		if err := json.Unmarshal(b, &c); err != nil {
			return Client{}, fmt.Errorf("parse %s: %w", path, err)
		}
	}
	override := strings.TrimRight(getenv("SYNCEM_SERVER"), "/")
	if v := getenv("SYNCEM_TOKEN"); v != "" {
		c.Token = v
		c.Controls, c.ClusterID, c.Expires = nil, "", 0
		if override != "" {
			c.Server = override
		}
	} else if override != "" {
		if c.Token == "" {
			c.Server = override
		} else {
			c.ServerOverride = override
		}
	}
	c.Server = strings.TrimRight(c.Server, "/")
	return c, nil
}

// SaveClient writes the login with owner-only permissions.
func SaveClient(path string, c Client) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
