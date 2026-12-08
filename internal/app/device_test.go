package app_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
)

func TestDeviceStart(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	status, data := deviceRequest(t, n.URL+"/api/device/start", url.Values{"client_name": {"test terminal"}})
	if status != http.StatusOK || data["device_code"] == "" || data["user_code"] == "" ||
		data["verification_uri"] != n.URL+"/device" || data["expires_in"] != float64(600) || data["interval"] != float64(5) {
		t.Fatalf("device start: HTTP %d, %v", status, data)
	}
}

func TestDeviceStartRateLimit(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	for i := range 11 {
		status, _ := deviceRequest(t, n.URL+"/api/device/start", nil)
		want := http.StatusOK
		if i == 10 {
			want = http.StatusTooManyRequests
		}
		if status != want {
			t.Fatalf("start %d: HTTP %d, want %d", i+1, status, want)
		}
	}
}

func TestDevicePoll(t *testing.T) {
	n, advance := deviceNode(t)
	_, data := deviceRequest(t, n.URL+"/api/device/start", nil)
	form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {data["device_code"].(string)}}
	status, poll := deviceRequest(t, n.URL+"/api/device/poll", form)
	if status != http.StatusBadRequest || poll["error"] != "slow_down" {
		t.Fatalf("early poll: HTTP %d, %v", status, poll)
	}
	advance(10 * time.Second)
	_, poll = deviceRequest(t, n.URL+"/api/device/poll", form)
	if poll["error"] != "authorization_pending" {
		t.Fatalf("pending poll: %v", poll)
	}
	advance(10 * time.Minute)
	_, poll = deviceRequest(t, n.URL+"/api/device/poll", form)
	if poll["error"] != "expired_token" {
		t.Fatalf("expired poll: %v", poll)
	}
}

func deviceNode(t *testing.T) (*apptest.Node, func(time.Duration)) {
	t.Helper()
	start := time.Now()
	var offset atomic.Int64
	n := apptest.Start(t, apptest.Options{Now: func() time.Time { return start.Add(time.Duration(offset.Load())) }})
	return n, func(d time.Duration) { offset.Add(int64(d)) }
}

func TestDeviceDecision(t *testing.T) {
	n, advance := deviceNode(t)
	c := browser(t)
	res, err := c.PostForm(n.URL+"/login", url.Values{"user": {apptest.Admin}, "password": {apptest.Password}})
	if err != nil || res.StatusCode != http.StatusSeeOther {
		t.Fatalf("browser login: %v, %v", res, err)
	}
	res.Body.Close()
	owner := token(t, n.URL, apptest.Admin, apptest.Password)
	for _, path := range []string{"/drop", "/private"} {
		res, body := send(t, nil, req{method: "MKCOL", url: n.URL + path, bearer: owner})
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: HTTP %d %s", path, res.StatusCode, body)
		}
	}
	for _, mode := range []string{"deny", "scoped", "full"} {
		t.Run(mode, func(t *testing.T) {
			_, start := deviceRequest(t, n.URL+"/api/device/start", nil)
			decision := map[string]any{"code": start["user_code"], "mode": mode}
			submit := func(hdr map[string]string) (int, string) {
				body, _ := json.Marshal(decision)
				res, result := send(t, c, req{method: "POST", url: n.URL + "/api/device/decision", hdr: hdr, body: string(body)})
				return res.StatusCode, result
			}
			if status, _ := submit(nil); status != http.StatusForbidden {
				t.Fatalf("missing CSRF header: %d", status)
			}
			switch mode {
			case "scoped":
				if status, body := submit(api); status != http.StatusBadRequest {
					t.Fatalf("empty scopes: %d %s", status, body)
				}
				decision["scopes"] = []map[string]string{{"node_id": n.App.Control.NodeID(), "path": "/drop", "access": "read"}}
			case "full":
				if status, body := submit(api); status != http.StatusForbidden {
					t.Fatalf("full access without password: %d %s", status, body)
				}
				decision["password"] = apptest.Password
			}
			if status, body := submit(api); status != http.StatusNoContent {
				t.Fatalf("decision: %d %s", status, body)
			}
			advance(5 * time.Second)
			form := url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {start["device_code"].(string)}}
			status, poll := deviceRequest(t, n.URL+"/api/device/poll", form)
			if mode == "deny" {
				if poll["error"] != "access_denied" {
					t.Fatalf("denied poll: %d %v", status, poll)
				}
				return
			}
			secret, _ := poll["access_token"].(string)
			if status != http.StatusOK || secret == "" {
				t.Fatalf("approved poll: %d %v", status, poll)
			}
			res, _ := send(t, nil, req{method: "GET", url: n.URL + "/api/admin/users", bearer: secret})
			want, days := http.StatusForbidden, 90
			if mode == "full" {
				want, days = http.StatusOK, 30
			}
			if res.StatusCode != want || poll["expires_in"] != float64(days*86400) {
				t.Fatalf("%s token access: %d, expiry %v", mode, res.StatusCode, poll["expires"])
			}
			if mode == "scoped" {
				for _, step := range []struct {
					method, path string
					status       int
				}{{"GET", "/drop/?json", 200}, {"GET", "/private/?json", 404}, {"MKCOL", "/drop/new", 403}} {
					res, _ := send(t, nil, req{method: step.method, url: n.URL + step.path, bearer: secret})
					if res.StatusCode != step.status {
						t.Errorf("%s %s: HTTP %d, want %d", step.method, step.path, res.StatusCode, step.status)
					}
				}
			}
			_, redeemed := deviceRequest(t, n.URL+"/api/device/poll", form)
			if redeemed["error"] != "expired_token" {
				t.Fatalf("second redemption: %v", redeemed)
			}
		})
	}
}

func deviceRequest(t *testing.T, endpoint string, form url.Values) (int, map[string]any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(body, &data); err != nil {
		t.Fatalf("HTTP %d: %q", res.StatusCode, body)
	}
	return res.StatusCode, data
}
