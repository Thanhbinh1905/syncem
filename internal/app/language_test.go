package app_test

import (
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
	"github.com/Thanhbinh1905/syncem/web"
)

func languageText(vietnamese, english string) string {
	if lang := strings.ToLower(strings.TrimSpace(os.Getenv("SYNCEM_E2E_LANGUAGE"))); lang == "en" {
		return english
	}
	return vietnamese
}

func TestBrowserLanguageSelection(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	for _, tt := range []struct {
		name, accept, cookie, want string
	}{
		{name: "fallback is English", want: `lang="en"`},
		{name: "Vietnamese browser", accept: "vi-VN,vi;q=0.9", want: `lang="vi"`},
		{name: "cookie overrides browser", accept: "vi-VN", cookie: "en", want: `lang="en"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, n.URL+"/login", nil)
			if err != nil {
				t.Fatal(err)
			}
			if tt.accept != "" {
				req.Header.Set("Accept-Language", tt.accept)
			}
			if tt.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "syncem_lang", Value: tt.cookie})
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			body, err := io.ReadAll(res.Body)
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != http.StatusOK || !strings.Contains(string(body), tt.want) || !strings.Contains(string(body), "data-lang-switch") {
				t.Fatalf("response %d missing %q or language switch: %s", res.StatusCode, tt.want, body)
			}
		})
	}
}

func TestEnglishKeepsVietnameseFileAndFolderNames(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	for _, item := range []struct{ method, path, body string }{
		{"MKCOL", "/Th%C6%B0%20m%E1%BB%A5c%20m%E1%BB%9Bi%202024", ""},
		{http.MethodPut, "/T%E1%BA%A3i%20l%C3%AAn.txt", "content"},
	} {
		req, err := http.NewRequest(item.method, n.URL+item.path, strings.NewReader(item.body))
		if err != nil {
			t.Fatal(err)
		}
		req.SetBasicAuth(apptest.Admin, apptest.Password)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: %d", item.path, res.StatusCode)
		}
	}
	req, err := http.NewRequest(http.MethodGet, n.URL+"/?json", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(apptest.Admin, apptest.Password)
	req.AddCookie(&http.Cookie{Name: "syncem_lang", Value: "en"})
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Thư mục mới 2024", "Tải lên.txt"} {
		if !strings.Contains(string(body), name) {
			t.Errorf("English page changed or omitted user name %q", name)
		}
	}
}

func TestBrowserLanguageOnFileAndManagePages(t *testing.T) {
	n := apptest.Start(t, apptest.Options{})
	for _, lang := range []string{"en", "vi"} {
		c := browser(t)
		if res, err := c.PostForm(n.URL+"/login", url.Values{"user": {apptest.Admin}, "password": {apptest.Password}}); err != nil {
			t.Fatal(err)
		} else {
			res.Body.Close()
		}
		for _, path := range []string{"/", "/__syncem/manage"} {
			req, err := http.NewRequest(http.MethodGet, n.URL+path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.AddCookie(&http.Cookie{Name: "syncem_lang", Value: lang})
			res, err := c.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(res.Body)
			res.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != http.StatusOK || !strings.Contains(string(body), `lang="`+lang+`"`) {
				t.Fatalf("%s with %s language: %d, expected html lang", path, lang, res.StatusCode)
			}
		}
	}
}

// A language chosen on the Account page follows the user to every node, over
// the browser's own language and an older cookie.
func TestUserLanguageFollowsAcrossNodes(t *testing.T) {
	pc := apptest.Start(t, apptest.Options{Name: "PC"})
	laptop := apptest.Start(t, apptest.Options{Join: pc.JoinCode(t), Name: "Laptop"})
	other := "en"
	if web.LanguageFromRequest(&http.Request{Header: http.Header{"Accept-Language": {languageText("vi", "en")}}}) == "en" {
		other = "vi"
	}
	c := browser(t)
	if res, err := c.PostForm(pc.URL+"/login", url.Values{"user": {apptest.Admin}, "password": {apptest.Password}}); err != nil || res.StatusCode != 303 {
		t.Fatalf("login: %v", err)
	}
	if res, _ := send(t, c, req{method: "PUT", url: pc.URL + "/api/me/language", body: `{"lang": "xx"}`, hdr: api}); res.StatusCode != 400 {
		t.Errorf("unknown language: %d", res.StatusCode)
	}
	res, body := send(t, c, req{method: "PUT", url: pc.URL + "/api/me/language", body: `{"lang": "` + other + `"}`, hdr: api})
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Set-Cookie"), "syncem_lang="+other) {
		t.Fatalf("choose: %d %s %q", res.StatusCode, body, res.Header.Get("Set-Cookie"))
	}
	// The device page keeps a cookie-only switch, so it honours the cookie.
	// Manage follows the account, resets the cookie and reports the saved choice.
	pcURL, _ := url.Parse(pc.URL)
	c.Jar.SetCookies(pcURL, []*http.Cookie{{Name: "syncem_lang", Value: languageText("vi", "en"), Path: "/"}})
	if _, page := send(t, c, req{method: "GET", url: pc.URL + "/device", hdr: map[string]string{"Accept": "text/html"}}); !strings.Contains(page, `<html lang="`+languageText("vi", "en")+`"`) {
		t.Errorf("device page ignored the cookie switch")
	}
	_, page := send(t, c, req{method: "GET", url: pc.URL + "/__syncem/manage", hdr: map[string]string{"Accept": "text/html"}})
	data := page[strings.Index(page, `<template id="manage-data">`)+len(`<template id="manage-data">`):]
	raw, err := base64.StdEncoding.DecodeString(data[:strings.Index(data, "</template>")])
	if err != nil || !strings.Contains(page, `<html lang="`+other+`"`) || !strings.Contains(string(raw), `"lang":"`+other+`"`) {
		t.Errorf("manage page: err %v, data %s", err, raw)
	}

	apptest.WaitFor(t, "the language on the laptop", func() bool {
		for _, u := range laptop.App.Member.Policy().Users {
			if u.Name == apptest.Admin {
				return u.Lang == other
			}
		}
		return false
	})

	// The laptop serves the chosen language over an older cookie for the
	// other one, and sets a cookie to match.
	res, page = send(t, nil, req{method: "GET", url: laptop.URL + "/", bearer: token(t, pc.URL, apptest.Admin, apptest.Password),
		hdr: map[string]string{"Accept": "text/html", "Cookie": "syncem_lang=" + languageText("vi", "en")}})
	if !strings.Contains(page, `<html lang="`+other+`"`) || !slices.ContainsFunc(res.Cookies(), func(c *http.Cookie) bool { return c.Name == "syncem_lang" && c.Value == other }) {
		t.Fatalf("laptop files page: %d, cookies %v", res.StatusCode, res.Cookies())
	}
}
