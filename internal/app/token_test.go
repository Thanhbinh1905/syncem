package app_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
)

func TestTokenLifetime(t *testing.T) {
	n := apptest.Start(t, apptest.Options{Domain: "shared.example.com"})
	owner := token(t, n.URL, apptest.Admin, apptest.Password)
	for _, entry := range []struct {
		json string
		days int
	}{
		{`{}`, 90}, {`{"expiry":"7d"}`, 7}, {`{"expiry":"30d"}`, 30}, {`{"expiry":"90d"}`, 90}, {`{"expiry":"1y"}`, 365}, {`{"expiry":"never"}`, 0},
	} {
		res, body := send(t, nil, req{method: "POST", url: n.URL + "/api/me/tokens", hdr: api, body: entry.json, bearer: owner})
		var issued struct {
			Token, Server string
			Expires       int64
		}
		if err := json.Unmarshal([]byte(body), &issued); res.StatusCode != http.StatusOK || err != nil || issued.Token == "" || issued.Server != "https://shared.example.com" {
			t.Fatalf("create token: HTTP %d, server %q, decode %v", res.StatusCode, issued.Server, err)
		}
		if entry.days == 0 && issued.Expires != 0 || entry.days != 0 && time.Until(time.Unix(issued.Expires, 0)).Round(time.Minute) != time.Duration(entry.days)*24*time.Hour {
			t.Fatalf("expiry for %s: %d", entry.json, issued.Expires)
		}
	}
}

func TestTokenRejectsInvalidScopePaths(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	owner := token(t, n.URL, apptest.Admin, apptest.Password)
	for _, path := range []string{"", "../Archive", "./Archive", "Archive//2025", "Archive/../Drop", "Archive\\2025", "Archive\x00"} {
		t.Run(path, func(t *testing.T) {
			encoded, _ := json.Marshal(path)
			body := fmt.Sprintf(`{"scopes":[{"node_id":%q,"path":%s,"access":"read"}]}`, n.App.NodeID, encoded)
			res, body := send(t, nil, req{method: "POST", url: n.URL + "/api/me/tokens", hdr: api, body: body, bearer: owner})
			if res.StatusCode != http.StatusBadRequest {
				t.Errorf("got %d, want 400 (%s)", res.StatusCode, body)
			}
		})
	}
	res, body := send(t, nil, req{method: "POST", url: n.URL + "/api/me/tokens", hdr: api, body: `{"scopes":[]}`, bearer: owner})
	if res.StatusCode != http.StatusBadRequest {
		t.Errorf("empty scope list: got %d, want 400 (%s)", res.StatusCode, body)
	}
}

func TestTokenScopesAcrossNodes(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	laptop := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t), Name: "Laptop"})
	owner := token(t, pc.URL, apptest.Admin, apptest.Password)
	for _, base := range []string{pc.URL, laptop.URL} {
		apptest.WaitFor(t, "owner session on "+base, func() bool {
			res, _ := send(t, nil, req{method: "GET", url: base + "/?json", bearer: owner})
			return res.StatusCode == http.StatusOK
		})
		for _, folder := range []string{"Archive", "Books", "Drop", "Private"} {
			res, body := send(t, nil, req{method: "MKCOL", url: base + "/" + folder, bearer: owner})
			if res.StatusCode != http.StatusCreated {
				t.Fatalf("create %s: %d %s", folder, res.StatusCode, body)
			}
		}
	}
	for _, n := range []*apptest.Node{pc, laptop} {
		res, _ := send(t, nil, req{method: "GET", url: n.URL + "/api/cluster/token-folders?path=/Ar", bearer: owner})
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("peer folder lookup accepted an account token: %d", res.StatusCode)
		}
		res, body := send(t, nil, req{method: "GET", url: pc.URL + "/api/me/token-folders?node=" + n.App.NodeID + "&path=/Ar", bearer: owner})
		var result struct {
			Folders []string
			Status  string
		}
		if res.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &result) != nil || result.Status != "missing" || len(result.Folders) != 1 || result.Folders[0] != "/Archive" {
			t.Errorf("folder suggestions for %s: %d %s", n.URL, res.StatusCode, body)
		}
	}
	body := fmt.Sprintf(`{"scopes":[{"node_id":%q,"path":"Archive","access":"read"},{"node_id":%q,"path":"Drop","access":"write"},{"node_id":%q,"path":"Books","access":"read"},{"node_id":%q,"path":"Drop","access":"read"}]}`, pc.App.NodeID, laptop.App.NodeID, laptop.App.NodeID, laptop.App.NodeID)
	res, body := send(t, nil, req{method: "POST", url: pc.URL + "/api/me/tokens", hdr: api, body: body, bearer: owner})
	var issued struct{ Token string }
	if res.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &issued) != nil || issued.Token == "" {
		t.Fatalf("issue scoped token: %d %s", res.StatusCode, body)
	}
	apptest.WaitFor(t, "token on laptop", func() bool {
		res, _ := send(t, nil, req{method: "GET", url: laptop.URL + "/api/me", bearer: issued.Token})
		return res.StatusCode == http.StatusOK
	})
	for _, step := range []struct {
		base, method, path string
		want               int
	}{
		{pc.URL, "GET", "/Archive/?json", 200},
		{pc.URL, "PUT", "/Archive/file", 403},
		{pc.URL, "GET", "/Drop/?json", 404},
		{pc.URL, "GET", "/Private/?json", 404},
		{pc.URL, "GET", "/api/admin/users", 403},
		{laptop.URL, "GET", "/Drop/?json", 200},
		{laptop.URL, "PUT", "/Drop/file", 201},
		{laptop.URL, "GET", "/Drop/file", 200},
		{laptop.URL, "GET", "/Books/?json", 200},
		{laptop.URL, "PUT", "/Books/file", 403},
		{laptop.URL, "GET", "/Archive/?json", 404},
		{pc.URL, "POST", "/api/me/tokens", 403},
		{pc.URL, "GET", "/api/me/token-folders?node=" + pc.App.NodeID + "&path=/", 403},
		{laptop.URL, "GET", "/api/me/sessions", 403},
	} {
		res, body := send(t, nil, req{method: step.method, url: step.base + step.path, hdr: api, bearer: issued.Token, body: "test"})
		if res.StatusCode != step.want {
			t.Errorf("%s %s: got %d, want %d (%s)", step.method, step.path, res.StatusCode, step.want, strings.TrimSpace(body))
		}
	}
	for _, step := range []struct {
		base, path string
		want       int
	}{
		{pc.URL, "/dav/Archive/", http.StatusMultiStatus},
		{laptop.URL, "/dav/Drop/", http.StatusMultiStatus},
		{laptop.URL, "/dav/Private/", http.StatusNotFound},
	} {
		res, body := send(t, nil, req{method: "PROPFIND", url: step.base + step.path, hdr: map[string]string{"Depth": "1"}, basic: [2]string{apptest.Admin, issued.Token}})
		if res.StatusCode != step.want {
			t.Errorf("WebDAV %s: got %d, want %d (%s)", step.path, res.StatusCode, step.want, body)
		}
	}
}
