package control

import (
	"slices"
	"strings"
)

// ThemeRec is a theme an admin installed from GitHub. Its files live in the
// node's theme store under Hash; the record says where they came from.
type ThemeRec struct {
	ID        string `json:"id"` // owner/repo in lower case
	Hash      string `json:"hash"`
	Name      string `json:"name"`
	Repo      string `json:"repo"`
	Ref       string `json:"ref"` // release tag or branch
	Release   bool   `json:"release,omitempty"`
	Commit    string `json:"commit"`
	Installed int64  `json:"installed"`
}

// Themes lists the installed themes by ID.
func (s *Service) Themes() []ThemeRec {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.st.Themes)
	slices.SortFunc(out, func(a, b ThemeRec) int { return strings.Compare(a.ID, b.ID) })
	return out
}

// InstallTheme adds a theme, or replaces the one with the same ID.
func (s *Service) InstallTheme(r ThemeRec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.Installed = s.now().Unix()
	if i := slices.IndexFunc(s.st.Themes, func(t ThemeRec) bool { return t.ID == r.ID }); i >= 0 {
		s.st.Themes[i] = r
	} else {
		s.st.Themes = append(s.st.Themes, r)
	}
	return s.publishLocked()
}

// RemoveTheme uninstalls a theme; its users get the default theme.
func (s *Service) RemoveTheme(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.st.Themes)
	s.st.Themes = slices.DeleteFunc(s.st.Themes, func(t ThemeRec) bool { return t.ID == id })
	if len(s.st.Themes) == n {
		return ErrNotFound
	}
	for i := range s.st.Users {
		if s.st.Users[i].Theme == id {
			s.st.Users[i].Theme = ""
		}
	}
	return s.publishLocked()
}

// SetUserTheme records a user's theme; "" is the default. The caller checks
// that the theme exists.
func (s *Service) SetUserTheme(userID, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.userLocked(userID)
	if u == nil {
		return ErrNotFound
	}
	u.Theme = id
	return s.publishLocked()
}

// SetUserLanguage records a user's UI language; "" follows the browser. The
// caller checks that the language exists.
func (s *Service) SetUserLanguage(userID, lang string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	u := s.userLocked(userID)
	if u == nil {
		return ErrNotFound
	}
	u.Lang = lang
	return s.publishLocked()
}
