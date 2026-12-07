package node

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/cluster"
	"github.com/Thanhbinh1905/syncem/internal/relay"
)

// CheckRelayName prepares an inherited claim only if DNS points to the relay.
func CheckRelayName(ctx context.Context, s cluster.Settings, name, code string) cluster.Settings {
	if s.RelayDisabled || name == "" || (code == "" && s.RelayCode == "") {
		return s
	}
	if code == "" {
		code = s.RelayCode
	}
	if s.RelayTarget == name && s.RelayCode == code && s.RelayNote == "" {
		return s
	}
	s.RelayTarget = name
	s.RelayNote = ""
	pairing, err := relay.ParsePairing(code)
	if err != nil {
		s.RelayNote = "Relay claim skipped: invalid relay pairing code"
		return s
	}
	host, _, err := net.SplitHostPort(pairing.Addr)
	if err != nil {
		s.RelayNote = "Relay claim skipped: invalid relay address"
		return s
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	names, nameErr := net.DefaultResolver.LookupNetIP(ctx, "ip", name+".")
	servers, relayErr := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if nameErr == nil && relayErr == nil && len(names) > 0 && allIPsMatchRelay(names, servers) {
		s.RelayCode, s.RelayHost = code, name
	} else {
		s.RelayNote = fmt.Sprintf("Relay claim skipped: point DNS for %s to %s (A, AAAA or CNAME as appropriate)", name, host)
	}
	return s
}

func allIPsMatchRelay(names, relayIPs []netip.Addr) bool {
	for _, ip := range names {
		if !slices.ContainsFunc(relayIPs, func(r netip.Addr) bool { return ip.Unmap() == r.Unmap() }) {
			return false
		}
	}
	return true
}

// ApplyRelayName applies a name from the control's policy feed.
func (r *Runtime) ApplyRelayName(ctx context.Context, name, code string) error {
	base := r.Settings()
	s := CheckRelayName(ctx, base, name, code)
	if s.Equal(base) {
		return nil
	}
	if _, err := r.UpdateFrom(&base, s); err != nil {
		return err
	}
	if s.RelayNote != "" {
		r.log.Warn(s.RelayNote)
	}
	return nil
}
