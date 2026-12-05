// Package tailnet finds the HTTPS address Tailscale Serve gives this node.
package tailnet

import (
	"context"
	"encoding/json"
	"net"
	"os/exec"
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
	Web map[string]Site `json:"Web"`
}

// Detect returns https://<node>.<tailnet>.ts.net when `tailscale serve` proxies
// the root of that name to the local port, or "" when it does not.
func Detect(ctx context.Context, port string) string {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var st status
	if out, err := exec.CommandContext(ctx, "tailscale", "status", "--json", "--peers=false").Output(); err != nil || json.Unmarshal(out, &st) != nil {
		return ""
	}
	dns := strings.TrimSuffix(st.Self.DNSName, ".")
	if dns == "" {
		return ""
	}
	var sc serveConfig
	if out, err := exec.CommandContext(ctx, "tailscale", "serve", "status", "--json").Output(); err != nil || json.Unmarshal(out, &sc) != nil {
		return ""
	}
	return Match(sc.Web, dns, port)
}

// Match finds the served URL whose root handler proxies to the local port.
func Match(web map[string]Site, dns, port string) string {
	for hostport, site := range web {
		host, p, err := net.SplitHostPort(hostport)
		if err != nil || !strings.EqualFold(host, dns) {
			continue
		}
		h, ok := site.Handlers["/"]
		if !ok || !proxiesTo(h.Proxy, port) {
			continue
		}
		if p == "443" {
			return "https://" + host
		}
		return "https://" + host + ":" + p
	}
	return ""
}

func proxiesTo(proxy, port string) bool {
	proxy = strings.TrimPrefix(strings.TrimPrefix(proxy, "http://"), "https+insecure://")
	host, p, err := net.SplitHostPort(strings.TrimRight(proxy, "/"))
	if err != nil {
		return proxy == port
	}
	return p == port && (host == "127.0.0.1" || host == "localhost" || host == "::1")
}
