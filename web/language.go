package web

import (
	"net/http"
	"regexp"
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
// preferred language the catalog has, or English. A tag such as pt-BR matches
// a pt-BR catalog first, then pt.
func LanguageFromRequest(r *http.Request) string {
	if cookie, err := r.Cookie(languageCookie); err == nil && HasLanguage(cookie.Value) {
		return cookie.Value
	}
	best, bestQ := defaultLanguage, 0.0
	for _, part := range strings.Split(strings.Join(r.Header.Values("Accept-Language"), ","), ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		q, ok := weight(params)
		if !ok {
			continue
		}
		if lang, ok := catalogLanguage(catalogs, strings.TrimSpace(tag)); ok && q > bestQ {
			best, bestQ = lang, q
		}
	}
	return best
}

// qvalue is the HTTP weight grammar: 0 to 1 with at most three decimals.
var qvalue = regexp.MustCompile(`^(?:0(?:\.[0-9]{0,3})?|1(?:\.0{0,3})?)$`)

// weight reads the parameters of an Accept-Language entry: 1 when there are
// none, and not ok for anything but a single valid q.
func weight(params string) (float64, bool) {
	params = strings.TrimSpace(params)
	if params == "" {
		return 1, true
	}
	name, value, _ := strings.Cut(params, "=")
	value = strings.TrimSpace(value)
	if !strings.EqualFold(strings.TrimSpace(name), "q") || !qvalue.MatchString(value) {
		return 0, false
	}
	q, err := strconv.ParseFloat(value, 64)
	return q, err == nil
}

// catalogLanguage finds the key in langs for a language tag, ignoring case,
// trying the whole tag before shorter prefixes.
func catalogLanguage(langs map[string]map[string]string, tag string) (string, bool) {
	for tag != "" {
		for lang := range langs {
			if strings.EqualFold(lang, tag) {
				return lang, true
			}
		}
		i := strings.LastIndex(tag, "-")
		if i < 0 {
			break
		}
		tag = tag[:i]
	}
	return "", false
}

// SetLanguageCookie stores a language in the browser for a year.
func SetLanguageCookie(w http.ResponseWriter, r *http.Request, lang string) {
	http.SetCookie(w, &http.Cookie{Name: languageCookie, Value: lang, Path: "/", MaxAge: int((365 * 24 * time.Hour).Seconds()),
		SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil})
}

// Language picks the language of the Files and Manage pages: the signed-in
// user's choice, else LanguageFromRequest. It brings the cookie up to date, so
// API messages and the pages with a cookie-only switch follow the choice too.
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
