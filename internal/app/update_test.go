package app_test

import (
	"net/http"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
)

func TestUpdateEndpoints(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	health, body := send(t, nil, req{method: http.MethodGet, url: n.URL + "/healthz"})
	if health.StatusCode != http.StatusOK || health.Header.Get("Syncem-Version") == "" || body != "ok\n" {
		t.Fatalf("health must report the running version: %d %v %q", health.StatusCode, health.Header, body)
	}
	res, _ := send(t, nil, req{method: http.MethodGet, url: n.URL + "/api/admin/update"})
	if res.StatusCode != http.StatusUnauthorized {
		t.Fatalf("update check must require admin access: HTTP %d", res.StatusCode)
	}
	auth := token(t, n.URL, admin[0], admin[1])
	res, _ = send(t, nil, req{method: http.MethodGet, url: n.URL + "/api/admin/update", bearer: auth})
	if res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusOK {
		t.Fatalf("admin update check: HTTP %d", res.StatusCode)
	}
}
