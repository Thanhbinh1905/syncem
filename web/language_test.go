package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLanguageFromRequest(t *testing.T) {
	tests := []struct {
		name   string
		cookie string
		accept string
		want   string
	}{
		{name: "cookie overrides Vietnamese browser", cookie: "en", accept: "vi-VN,vi;q=0.9", want: "en"},
		{name: "Vietnamese browser", accept: "vi-VN,vi;q=0.9,en;q=0.8", want: "vi"},
		{name: "default English", accept: "zz-ZZ,zz;q=0.9", want: "en"},
		{name: "invalid cookie falls back", cookie: "zz", accept: "vi", want: "vi"},
		{name: "first supported language wins", accept: "zz-ZZ,vi;q=0.8,en;q=0.5", want: "vi"},
		{name: "higher weight wins over order", accept: "vi;q=0.4,en-GB;q=0.9", want: "en"},
		{name: "refused language is skipped", accept: "vi;q=0", want: "en"},
		{name: "region tag falls back to its language", accept: "VI-vn", want: "vi"},
		{name: "uppercase Q refuses a language", accept: "vi;Q=0,en;q=0.8", want: "en"},
		{name: "malformed weight is ignored", accept: "vi;q=abc,en;q=0.5", want: "en"},
		{name: "weight above one is ignored", accept: "vi;q=2,en;q=0.5", want: "en"},
		{name: "exponent weight is ignored", accept: "vi;q=1e0,en;q=0.8", want: "en"},
		{name: "four decimals are ignored", accept: "vi;q=0.9999,en;q=0.8", want: "en"},
		{name: "unknown parameter is ignored", accept: "vi;foo=bar,en;q=0.8", want: "en"},
		{name: "empty parameter is ignored", accept: "vi;,en;q=0.8", want: "en"},
		{name: "spaces around equals are ignored", accept: "vi;q = 1,en;q=0.8", want: "en"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			if tt.cookie != "" {
				r.AddCookie(&http.Cookie{Name: "syncem_lang", Value: tt.cookie})
			}
			r.Header.Set("Accept-Language", tt.accept)
			if got := LanguageFromRequest(r); got != tt.want {
				t.Fatalf("LanguageFromRequest() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLanguageFromRequestReadsEveryHeaderLine(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Add("Accept-Language", "en;q=0.2")
	r.Header.Add("Accept-Language", "vi;q=0.9")
	if got := LanguageFromRequest(r); got != "vi" {
		t.Fatalf("LanguageFromRequest() = %q, want vi", got)
	}
}

func TestCatalogLanguagePrefersTheWholeTag(t *testing.T) {
	langs := map[string]map[string]string{"pt-BR": {}, "pt": {}}
	for tag, want := range map[string]string{"pt-br": "pt-BR", "pt-PT": "pt", "pt": "pt", "zz-ZZ": ""} {
		if got, _ := catalogLanguage(langs, tag); got != want {
			t.Errorf("catalogLanguage(%q) = %q, want %q", tag, got, want)
		}
	}
}
