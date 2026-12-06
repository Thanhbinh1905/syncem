package control

import (
	"errors"
	"testing"

	"github.com/Thanhbinh1905/syncem/internal/policy"
)

func TestThemes(t *testing.T) {
	s, _, file := open(t)
	admin := must[policy.User](t)(s.Setup(s.SetupCode(), "admin", "password1"))

	rec := ThemeRec{ID: "octo/paper", Hash: "0123456789abcdef", Name: "Paper", Repo: "octo/paper", Ref: "v1", Commit: "abc"}
	if err := s.InstallTheme(rec); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUserTheme(admin.ID, "octo/paper"); err != nil {
		t.Fatal(err)
	}
	p := s.Policy()
	if len(p.Themes) != 1 || p.Themes[0] != (policy.Theme{ID: "octo/paper", Hash: "0123456789abcdef"}) {
		t.Fatalf("policy themes = %+v", p.Themes)
	}
	if u, _ := p.User(admin.ID); u.Theme != "octo/paper" {
		t.Fatalf("policy user theme = %q", u.Theme)
	}

	// An update replaces the record under the same ID and keeps who uses it.
	rec.Hash, rec.Ref = "fedcba9876543210", "v2"
	if err := s.InstallTheme(rec); err != nil {
		t.Fatal(err)
	}
	if got := s.Themes(); len(got) != 1 || got[0].Hash != "fedcba9876543210" || got[0].Installed == 0 {
		t.Fatalf("themes = %+v", got)
	}

	// The state survives a restart.
	again, err := Open(file, "pc", s.now)
	if err != nil {
		t.Fatal(err)
	}
	if u, _ := again.Policy().User(admin.ID); u.Theme != "octo/paper" || len(again.Themes()) != 1 {
		t.Fatalf("after reopen: %+v %+v", u, again.Themes())
	}

	// Removing a theme moves its users back to the default.
	if err := s.RemoveTheme("octo/paper"); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.Policy().User(admin.ID); u.Theme != "" || len(s.Policy().Themes) != 0 {
		t.Fatalf("after removal: %+v %+v", u, s.Policy().Themes)
	}
	if err := s.RemoveTheme("octo/paper"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second removal: %v", err)
	}
	if err := s.SetUserTheme("nobody", "notebook"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown user: %v", err)
	}
}
