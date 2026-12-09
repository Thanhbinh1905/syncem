package web

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	languageCookie  = "syncem_lang"
	defaultLanguage = "en"
)

// HasLanguage reports whether the catalog has a language.
func HasLanguage(lang string) bool {
	_, ok := catalogs[lang]
	return ok
}

// LanguageFromRequest returns the stored language, or the browser's most
// preferred language the catalog has, or English.
func LanguageFromRequest(r *http.Request) string {
	if cookie, err := r.Cookie(languageCookie); err == nil && HasLanguage(cookie.Value) {
		return cookie.Value
	}
	best, bestQ := defaultLanguage, 0.0
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				q = f
			}
		}
		if q > bestQ && HasLanguage(base) {
			best, bestQ = base, q
		}
	}
	return best
}

// SetLanguageCookie stores a language in the browser for a year.
func SetLanguageCookie(w http.ResponseWriter, r *http.Request, lang string) {
	http.SetCookie(w, &http.Cookie{Name: languageCookie, Value: lang, Path: "/", MaxAge: int((365 * 24 * time.Hour).Seconds()),
		SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil})
}

// Language picks the language of a page: the signed-in user's choice, else
// LanguageFromRequest. A signed-in page brings the cookie up to date, so API
// messages and pages shown before sign-in follow the user's choice too.
func (p *Pages) Language(w http.ResponseWriter, r *http.Request) string {
	if p.UserLanguage != nil {
		if lang, ok := p.UserLanguage(r); ok && HasLanguage(lang) {
			if cookie, err := r.Cookie(languageCookie); err != nil || cookie.Value != lang {
				SetLanguageCookie(w, r, lang)
			}
			return lang
		}
	}
	return LanguageFromRequest(r)
}
