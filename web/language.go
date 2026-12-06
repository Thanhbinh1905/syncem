package web

import (
	"net/http"
	"strings"
)

const languageCookie = "syncem_lang"

// LanguageFromRequest returns the stored language, or the browser's language.
func LanguageFromRequest(r *http.Request) string {
	if cookie, err := r.Cookie(languageCookie); err == nil {
		switch cookie.Value {
		case "vi", "en":
			return cookie.Value
		}
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Accept-Language"))), "vi") {
		return "vi"
	}
	return "en"
}
