package cli

import (
	"context"
	"flag"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
)

func adminJoinCode(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	fs := flag.NewFlagSet("join-code create", flag.ContinueOnError)
	var urls []string
	fs.Func("url", "", func(s string) error { urls = append(urls, s); return nil })
	pos, err := parse(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 0 {
		return nil, usageError{"unexpected arguments; use --url to select a control address"}
	}
	return createJoinCode(ctx, c, urls)
}

func createJoinCode(ctx context.Context, c managementTarget, urls []string) (managementResult, error) {
	if len(urls) == 0 {
		base := c.shareOrigin()
		urls = []string{base}
		for _, addr := range c.control.Addrs {
			if !slices.Contains(urls, addr.URL) {
				urls = append(urls, addr.URL)
			}
		}
		if slices.ContainsFunc(urls, func(u string) bool { return !joinLoopback(u) }) {
			urls = slices.DeleteFunc(urls, joinLoopback)
		}
	}
	return c.Manage(ctx, http.MethodPost, "api/admin/join-codes", managementResult{"urls": urls})
}

func joinLoopback(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	ip, _ := netip.ParseAddr(u.Hostname())
	return ip.Unmap().IsLoopback() || strings.EqualFold(strings.TrimSuffix(u.Hostname(), "."), "localhost")
}
