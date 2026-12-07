// Package cluster is a node's side of the cluster: its identity, its access
// settings, the addresses it can be reached at, and, on a member node, joining
// the control and following its policy.
package cluster

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/tailnet"
)

// Roles a node can have.
const (
	RoleControl = "control"
	RoleMember  = "member"
)

// Identity is <state dir>/node.json. A control's identity has only the role;
// its node ID lives in the control file.
type Identity struct {
	Role        string            `json:"role"`
	NodeID      string            `json:"node_id,omitempty"`
	ClusterID   string            `json:"cluster_id,omitempty"`
	ControlURLs []string          `json:"control_urls,omitempty"`
	Secret      string            `json:"secret,omitempty"`
	ControlKey  ed25519.PublicKey `json:"control_key,omitempty"`
	ControlNode string            `json:"control_node,omitempty"`
}

// LoadIdentity reads node.json. A missing file means this node is its own control.
func LoadIdentity(path string) (Identity, error) {
	var id Identity
	if err := readJSON(path, &id); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Identity{Role: RoleControl}, nil
		}
		return Identity{}, err
	}
	if id.Role != RoleControl && id.Role != RoleMember {
		return Identity{}, fmt.Errorf("%s: unknown role %q", path, id.Role)
	}
	return id, nil
}

// SaveIdentity writes node.json.
func SaveIdentity(path string, id Identity) error { return writeJSON(path, id) }

// Settings is <state dir>/access.json: how this node is reached, set on its Access page.
type Settings struct {
	Name          string   `json:"name"`
	Domain        string   `json:"domain,omitempty"`     // e.g. files.example.com, served on TLSAddr
	TLSAddr       string   `json:"tls_addr,omitempty"`   // e.g. :8443; empty means no direct TLS port
	RelayCode     string   `json:"relay_code,omitempty"` // pairing code printed by `syncem relay`
	RelayHost     string   `json:"relay_host,omitempty"` // the name this node claims on the relay
	Extra         []string `json:"extra,omitempty"`      // other URLs this node is reachable at
	RelayNote     string   `json:"relay_note,omitempty"`
	RelayTarget   string   `json:"relay_target,omitempty"` // last relay name applied from the control
	RelayDisabled bool     `json:"relay_disabled,omitempty"`
}

// Equal reports whether two settings are the same, treating no extra
// addresses and an empty list alike.
func (s Settings) Equal(o Settings) bool {
	return s.Name == o.Name && s.Domain == o.Domain && s.TLSAddr == o.TLSAddr &&
		s.RelayCode == o.RelayCode && s.RelayHost == o.RelayHost && s.RelayNote == o.RelayNote &&
		s.RelayTarget == o.RelayTarget && s.RelayDisabled == o.RelayDisabled && slices.Equal(s.Extra, o.Extra)
}

// LoadSettings reads access.json, defaulting the name to the host name.
func LoadSettings(path, hostname string) (Settings, error) {
	var s Settings
	if err := readJSON(path, &s); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Settings{}, err
	}
	if s.Name == "" {
		s.Name = hostname
	}
	return s, nil
}

// SaveSettings writes access.json.
func SaveSettings(path string, s Settings) error { return writeJSON(path, s) }

// Normalize trims the fields and checks them.
func (s Settings) Normalize() (Settings, error) {
	s.Name = strings.TrimSpace(s.Name)
	s.Domain = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s.Domain), "https://"), "http://")))
	s.Domain = strings.TrimRight(s.Domain, "/")
	s.TLSAddr = strings.TrimSpace(s.TLSAddr)
	if _, err := strconv.Atoi(s.TLSAddr); err == nil {
		s.TLSAddr = ":" + s.TLSAddr
	}
	s.RelayCode = strings.TrimSpace(s.RelayCode)
	s.RelayHost = strings.ToLower(strings.TrimSpace(s.RelayHost))
	if s.Name == "" {
		return s, errors.New("the machine needs a name")
	}
	if (s.Domain == "") != (s.TLSAddr == "") {
		return s, errors.New("a domain and a TLS port go together")
	}
	if (s.RelayCode == "") != (s.RelayHost == "") {
		return s, errors.New("a relay needs both the pairing code and a host name")
	}
	var extra []string
	for _, u := range s.Extra {
		u = strings.TrimRight(strings.TrimSpace(u), "/")
		if u == "" {
			continue
		}
		if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
			return s, fmt.Errorf("%q is not a URL", u)
		}
		extra = append(extra, u)
	}
	s.Extra = extra
	return s, nil
}

// Hosts are the names this node needs a certificate for.
func (s Settings) Hosts() []string {
	var out []string
	if s.Domain != "" {
		host, _, _ := strings.Cut(s.Domain, ":")
		out = append(out, host)
	}
	if s.RelayHost != "" {
		out = append(out, s.RelayHost)
	}
	return out
}

// Addresses lists the ways to reach this node, in the order clients should
// prefer. funnel marks the Tailscale URL as open to the Internet; relayVia is
// the relay server the pairing code points at.
func Addresses(s Settings, ts tailnet.Serve, relayVia string) []policy.Addr {
	out := []policy.Addr{}
	if ts.URL != "" {
		kind := "tailscale"
		if ts.Funnel {
			kind = "funnel"
		}
		out = append(out, policy.Addr{URL: ts.URL, Kind: kind})
	}
	if ts.Private != "" {
		out = append(out, policy.Addr{URL: ts.Private, Kind: "tailscale"})
	}
	if s.Domain != "" {
		out = append(out, policy.Addr{URL: "https://" + s.Domain, Kind: "domain"})
	}
	if s.RelayHost != "" {
		out = append(out, policy.Addr{URL: "https://" + s.RelayHost, Kind: "relay", Via: relayVia})
	}
	for _, u := range s.Extra {
		if !slices.ContainsFunc(out, func(a policy.Addr) bool { return a.URL == u }) {
			out = append(out, policy.Addr{URL: u, Kind: "extra"})
		}
	}
	return out
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return control.WriteFileAtomic(path, append(b, '\n'))
}
