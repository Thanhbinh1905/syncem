// Package tailnet finds the HTTPS address Tailscale Serve gives this node, and
// whether Funnel opens it to the Internet.
package tailnet

import (
	"context"
	"encoding/json"
	"net"
	"os/exec"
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

type serveConfig struct {
	TCP map[string]struct {
		HTTPS bool `json:"HTTPS"`
	} `json:"TCP"`
	Web         map[string]Site `json:"Web"`
	AllowFunnel map[string]bool `json:"AllowFunnel"`
}

// Serve is what Tailscale Serve offers for this node's port.
type Serve struct {
	URL    string // https://<node>.<tailnet>.ts.net[:port], or "" when nothing is served
	Funnel bool   // the URL is open to the Internet, not only the tailnet
}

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
	var best Serve
	bestPort := 0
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
		funnel := sc.AllowFunnel[hostport]
		if best.URL != "" && (best.Funnel && !funnel || best.Funnel == funnel && bestPort < n) {
			continue
		}
		u := "https://" + host
		if p != "443" {
			u += ":" + p
		}
		best, bestPort = Serve{URL: u, Funnel: funnel}, n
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
