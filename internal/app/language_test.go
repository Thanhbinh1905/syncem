package app_test

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/apptest"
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
