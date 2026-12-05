package cluster

import (
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/policy"
	"github.com/Thanhbinh1905/syncem/internal/tailnet"
)

func TestAddressesMarkFunnelAndRelayServer(t *testing.T) {
	s := Settings{Name: "pc", RelayCode: "sr1.x", RelayHost: "pc.example.com"}
	got := Addresses(s, tailnet.Serve{URL: "https://pc.tail.ts.net:8443", Funnel: true, Private: "https://pc.tail.ts.net"}, "vps.example.com:443")
	want := []policy.Addr{
		{URL: "https://pc.tail.ts.net:8443", Kind: "funnel"},
		{URL: "https://pc.tail.ts.net", Kind: "tailscale"},
		{URL: "https://pc.example.com", Kind: "relay", Via: "vps.example.com:443"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("address %d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if a := Addresses(s, tailnet.Serve{URL: "https://pc.tail.ts.net"}, ""); a[0].Kind != "tailscale" {
		t.Errorf("serve without Funnel: kind %q", a[0].Kind)
	}
}
