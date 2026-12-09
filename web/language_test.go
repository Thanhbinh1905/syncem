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
		{name: "default English", accept: "fr-FR,fr;q=0.9", want: "en"},
		{name: "invalid cookie falls back", cookie: "fr", accept: "vi", want: "vi"},
		{name: "first supported language wins", accept: "fr-FR,vi;q=0.8,en;q=0.5", want: "vi"},
		{name: "higher weight wins over order", accept: "vi;q=0.4,en-GB;q=0.9", want: "en"},
		{name: "refused language is skipped", accept: "vi;q=0", want: "en"},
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
