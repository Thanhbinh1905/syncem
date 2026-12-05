package transport

import (
	"net"
	"testing"
)

func TestEncryptedLink(t *testing.T) {
	tcp := func(ip string) net.Addr { return &net.TCPAddr{IP: net.ParseIP(ip), Port: 5000} }
	if !EncryptedLink(tcp("127.0.0.1")) || !EncryptedLink(tcp("::1")) {
		t.Error("loopback refused")
	}
	// An address in Tailscale's range that no Tailscale interface holds, as on a
	// carrier-grade NAT network, is not trusted.
	if EncryptedLink(tcp("100.127.255.254")) {
		t.Error("a CGNAT address not on a Tailscale interface was trusted")
	}
	if EncryptedLink(tcp("192.168.1.10")) {
		t.Error("a LAN address was trusted")
	}
}
