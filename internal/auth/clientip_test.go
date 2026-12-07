package auth

import (
	"net/http/httptest"
	"testing"
)

func TestClientIPTakesTheHopTheLocalProxyAdded(t *testing.T) {
	cases := []struct{ remote, xff, want string }{
		{"127.0.0.1:5000", "", "127.0.0.1"},
		{"127.0.0.1:5000", "100.101.102.103", "100.101.102.103"},
		{"127.0.0.1:5000", "6.6.6.6, 100.101.102.103", "100.101.102.103"},
		{"[::1]:5000", "6.6.6.6,100.101.102.103", "100.101.102.103"},
		{"203.0.113.9:5000", "6.6.6.6", "203.0.113.9"},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = c.remote
		if c.xff != "" {
			r.Header.Set("X-Forwarded-For", c.xff)
		}
		if got := ClientIP(r); got != c.want {
			t.Errorf("ClientIP(%s, XFF %q) = %q, want %q", c.remote, c.xff, got, c.want)
		}
	}
}
