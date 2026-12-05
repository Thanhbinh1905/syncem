// Package tailnet finds the HTTPS address Tailscale Serve gives this node, and
// whether Funnel opens it to the Internet.
package tailnet

import (
	"context"
	"encoding/json"
	"maps"
	"net"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"
)

type status struct {
	Self struct {
		DNSName string `json:"DNSName"`
	} `json:"Self"`
}

// Site is one served host:port in `tailscale serve status --json`.
type Site struct {
	Handlers map[string]struct {
		Proxy string `json:"Proxy"`
	} `json:"Handlers"`
}

type tcpPort struct {
	HTTPS bool `json:"HTTPS"`
}

type serveConfig struct {
	TCP         map[string]tcpPort     `json:"TCP"`
	Web         map[string]Site        `json:"Web"`
	AllowFunnel map[string]bool        `json:"AllowFunnel"`
	Foreground  map[string]serveConfig `json:"Foreground"` // `tailscale serve` sessions running in a terminal
}

func (sc serveConfig) flat() serveConfig {
	out := serveConfig{TCP: maps.Clone(sc.TCP), Web: maps.Clone(sc.Web), AllowFunnel: maps.Clone(sc.AllowFunnel)}
	if out.TCP == nil {
		out.TCP = map[string]tcpPort{}
	}
	if out.Web == nil {
		out.Web = map[string]Site{}
	}
	if out.AllowFunnel == nil {
		out.AllowFunnel = map[string]bool{}
	}
	for _, fg := range sc.Foreground {
		fg = fg.flat()
		maps.Copy(out.TCP, fg.TCP)
		maps.Copy(out.Web, fg.Web)
		maps.Copy(out.AllowFunnel, fg.AllowFunnel)
	}
	return out
}

// Serve is what Tailscale Serve offers for this node's port.
type Serve struct {
	URL    string // https://<node>.<tailnet>.ts.net[:port], or "" when nothing is served
	Funnel bool   // the URL is open to the Internet, not only the tailnet
	// Private is a tailnet-only URL for the same port when URL is a Funnel on
	// another port, so tailnet devices keep a route while public DNS settles.
	Private string
	// Foreground is set when URL belongs to a `tailscale serve` or `tailscale
	// funnel` session running in a terminal rather than the saved config.
	Foreground bool
	// FunnelPort is where Funnel can publish syncem alone: the served port when
	// it holds only syncem and Funnel supports it, otherwise a free Funnel port.
	// "" when there is none.
	FunnelPort string
}

var funnelPorts = []string{"443", "8443", "10000"}

// Detect reads `tailscale serve status` for a served name whose root proxies to
// the local port.
func Detect(ctx context.Context, port string) Serve {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return Serve{}
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var st status
	if out, err := exec.CommandContext(ctx, "tailscale", "status", "--json", "--peers=false").Output(); err != nil || json.Unmarshal(out, &st) != nil {
		return Serve{}
	}
	dns := strings.TrimSuffix(st.Self.DNSName, ".")
	if dns == "" {
		return Serve{}
	}
	var sc serveConfig
	if out, err := exec.CommandContext(ctx, "tailscale", "serve", "status", "--json").Output(); err != nil || json.Unmarshal(out, &sc) != nil {
		return Serve{}
	}
	return match(sc, dns, port)
}

// match finds the HTTPS listener whose root handler proxies to the local port.
// When several do, a Funnel one wins, then the lowest port, so the result is
// stable between polls.
func match(sc serveConfig, dns, port string) Serve {
	fg := map[string]bool{} // ports held by a foreground session, which a background Funnel cannot take over
	for _, s := range sc.Foreground {
		for p := range s.flat().TCP {
			fg[p] = true
		}
	}
	sc = sc.flat()
	var best Serve
	bestPort := 0
	private, privatePort := "", 0
	alone := map[string]bool{} // supported Funnel ports that serve syncem and nothing else
	for hostport, site := range sc.Web {
		host, p, err := net.SplitHostPort(hostport)
		if err != nil || !strings.EqualFold(host, dns) || !sc.TCP[p].HTTPS {
			continue
		}
		h, ok := site.Handlers["/"]
		if !ok || !proxiesTo(h.Proxy, port) {
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil {
			continue
		}
		if len(site.Handlers) == 1 && slices.Contains(funnelPorts, p) && !fg[p] {
			alone[p] = true
		}
		funnel := sc.AllowFunnel[hostport]
		u := "https://" + host
		if p != "443" {
			u += ":" + p
		}
		if !funnel && (private == "" || n < privatePort) {
			private, privatePort = u, n
		}
		if best.URL != "" && (best.Funnel && !funnel || best.Funnel == funnel && bestPort < n) {
			continue
		}
		best, bestPort = Serve{URL: u, Funnel: funnel, Foreground: fg[p]}, n
	}
	if best.Funnel {
		best.Private = private
		return best
	}
	if best.URL == "" {
		return best
	}
	if served := strconv.Itoa(bestPort); alone[served] {
		best.FunnelPort = served
		return best
	}
	for _, p := range funnelPorts {
		if alone[p] {
			best.FunnelPort = p
			return best
		}
	}
	for _, p := range funnelPorts {
		if _, used := sc.TCP[p]; !used {
			best.FunnelPort = p
			break
		}
	}
	return best
}

func proxiesTo(proxy, port string) bool {
	proxy = strings.TrimPrefix(strings.TrimPrefix(proxy, "http://"), "https+insecure://")
	host, p, err := net.SplitHostPort(strings.TrimRight(proxy, "/"))
	if err != nil {
		return proxy == port
	}
	return p == port && (host == "127.0.0.1" || host == "localhost" || host == "::1")
}
