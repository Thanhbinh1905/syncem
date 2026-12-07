package app_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/internal/control"
	"github.com/Thanhbinh1905/syncem/internal/policy"
)

func TestPublicLinkOption(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	ctrl := pc.App.Control
	inv, _, err := ctrl.CreateInvite(control.InviteSpec{Name: "kim", Grants: []policy.Grant{{NodeID: pc.App.NodeID, Path: "Share", Access: policy.Read}}})
	if err != nil {
		t.Fatal(err)
	}
	kim, err := ctrl.AcceptInvite(inv, "password9")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pc.Root, "Share"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pc.Root, "Share", "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	kimTok := token(t, pc.URL, "kim", "password9")
	create := func() (int, string) {
		res, body := send(t, nil, req{method: "POST", url: pc.URL + "/api/links", body: `{"path":"/Share/a.txt"}`, hdr: api, bearer: kimTok})
		return res.StatusCode, body
	}

	// linkable reports which listed entries the file browser offers a public link for.
	linkable := func(dir string) map[string]bool {
		_, body := send(t, nil, req{method: "GET", url: pc.URL + dir + "?json", bearer: kimTok})
		var v struct {
			Paths []struct {
				Name string
				Link bool
			}
		}
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			t.Fatalf("list %s: %v %s", dir, err, body)
		}
		out := map[string]bool{}
		for _, p := range v.Paths {
			out[p.Name] = p.Link
		}
		return out
	}

	// Off by default: a read grant is not enough.
	if status, body := create(); status != 403 {
		t.Fatalf("create without the option: %d %s", status, body)
	}
	if got := linkable("/Share/"); got["a.txt"] {
		t.Errorf("listing offers a link without the option: %v", got)
	}
	// An admin turns the option on through the Users API.
	adminTok := token(t, pc.URL, apptest.Admin, apptest.Password)
	res, body := send(t, nil, req{method: "PUT", url: pc.URL + "/api/admin/users/" + kim.ID + "/grants", hdr: api, bearer: adminTok,
		body: `{"grants":[{"node_id":"` + pc.App.NodeID + `","path":"/Share","access":"read","links":true}]}`})
	if res.StatusCode != 204 {
		t.Fatalf("set grants: %d %s", res.StatusCode, body)
	}
	_, body = send(t, nil, req{method: "GET", url: pc.URL + "/api/admin/users", bearer: adminTok})
	if !strings.Contains(body, `"links":true`) {
		t.Fatalf("users do not show the option: %s", body)
	}
	if got := linkable("/Share/"); !got["a.txt"] {
		t.Errorf("listing does not offer a link under the option: %v", got)
	}
	if got := linkable("/"); !got["Share"] {
		t.Errorf("the granted folder itself is not linkable: %v", got)
	}
	// This test node has no address outsiders can open, so creating explains that.
	status, body := create()
	var v struct{ Error, Code string }
	_ = json.Unmarshal([]byte(body), &v)
	if status != 409 || v.Code != "no_public_address" || !strings.Contains(v.Error, "relay") {
		t.Fatalf("create without a public address: %d %s", status, body)
	}
	// Creating needs the CSRF header like every other API call.
	res, _ = send(t, nil, req{method: "POST", url: pc.URL + "/api/links", body: `{"path":"/Share/a.txt"}`, bearer: kimTok})
	if res.StatusCode != 403 {
		t.Errorf("create without X-Syncem: %d", res.StatusCode)
	}
	// Public pages need no login and answer an unknown link plainly.
	res, body = send(t, nil, req{method: "GET", url: pc.URL + "/__syncem/s/AAAAAAAAAAAAAAAAAAAAAAAA", hdr: map[string]string{"Accept": "text/html"}})
	if res.StatusCode != 410 || !strings.Contains(body, `data-share="gone"`) || res.Header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("unknown link: %d %v", res.StatusCode, res.Header)
	}
}

func TestPublicLinkEndToEnd(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC", Domain: "files.example.test"})
	if err := os.WriteFile(filepath.Join(pc.Root, "photo.jpg"), []byte("jpeg"), 0o644); err != nil {
		t.Fatal(err)
	}
	adminTok := token(t, pc.URL, apptest.Admin, apptest.Password)
	res, body := send(t, nil, req{method: "POST", url: pc.URL + "/api/links", body: `{"path":"/photo.jpg","limit":1}`, hdr: api, bearer: adminTok})
	var v struct{ URL string }
	_ = json.Unmarshal([]byte(body), &v)
	if res.StatusCode != 200 || !strings.HasPrefix(v.URL, "https://files.example.test/__syncem/s/") {
		t.Fatalf("create: %d %s", res.StatusCode, body)
	}
	path := strings.TrimPrefix(v.URL, "https://files.example.test")
	// A visitor without an account, cookie or token.
	res, body = send(t, nil, req{method: "GET", url: pc.URL + path})
	if res.StatusCode != 200 || !strings.Contains(body, "photo.jpg") {
		t.Fatalf("visitor page: %d %s", res.StatusCode, body)
	}
	if res, body = send(t, nil, req{method: "GET", url: pc.URL + path + "/?download"}); res.StatusCode != 200 || body != "jpeg" {
		t.Fatalf("visitor download: %d %q", res.StatusCode, body)
	}
	if res, _ = send(t, nil, req{method: "GET", url: pc.URL + path + "/?download"}); res.StatusCode != 410 {
		t.Errorf("second download over a limit of one: %d", res.StatusCode)
	}
	_, body = send(t, nil, req{method: "GET", url: pc.URL + "/api/links", bearer: adminTok})
	if !strings.Contains(body, `"used":1`) || !strings.Contains(body, `"state":"used_up"`) {
		t.Errorf("links list: %s", body)
	}
}

func TestDriveFolderNamedSIsNotShadowed(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	if err := os.MkdirAll(filepath.Join(pc.Root, "s"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pc.Root, "s", "a.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	tok := token(t, pc.URL, apptest.Admin, apptest.Password)
	if res, body := send(t, nil, req{method: "GET", url: pc.URL + "/s/a.txt", bearer: tok}); res.StatusCode != 200 || body != "mine" {
		t.Errorf("file in the drive folder s: %d %q", res.StatusCode, body)
	}
}
