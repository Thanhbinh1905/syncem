package app_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
)

func TestSignInFormOrigin(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	body := url.Values{"user": {apptest.Admin}, "password": {apptest.Password}}.Encode()
	for _, c := range []struct {
		name string
		hdr  map[string]string
		want int
	}{
		{"own page", map[string]string{"Origin": n.URL, "Sec-Fetch-Site": "same-origin"}, http.StatusSeeOther},
		{"own page over plain HTTP", map[string]string{"Origin": n.URL}, http.StatusSeeOther},
		{"own page behind a proxy", map[string]string{"Origin": "http://files.example", "X-Forwarded-Host": "files.example"}, http.StatusSeeOther},
		{"no browser", nil, http.StatusSeeOther},
		{"another site", map[string]string{"Origin": "https://other.example", "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"another site over plain HTTP", map[string]string{"Origin": "http://other.example"}, http.StatusForbidden},
		{"hidden origin over plain HTTP", map[string]string{"Origin": "null"}, http.StatusForbidden},
	} {
		hdr := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
		for k, v := range c.hdr {
			hdr[k] = v
		}
		res, _ := send(t, nil, req{method: "POST", url: n.URL + "/login", hdr: hdr, body: body})
		if res.StatusCode != c.want || (len(res.Cookies()) > 0) != (c.want == http.StatusSeeOther) {
			t.Errorf("%s: %d with %d cookies, want %d", c.name, res.StatusCode, len(res.Cookies()), c.want)
		}
	}
}
