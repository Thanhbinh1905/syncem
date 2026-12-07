package links

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func open(t *testing.T) (*Store, *clock, string) {
	t.Helper()
	c := &clock{time.Unix(1_700_000_000, 0)}
	path := filepath.Join(t.TempDir(), "links.json")
	s, err := Open(path, c.now)
	if err != nil {
		t.Fatal(err)
	}
	return s, c, path
}

func TestCreateStoresOnlyAHashOfTheSecret(t *testing.T) {
	s, _, path := open(t)
	secret, l, err := s.Create(Spec{UserID: "u", Path: "Share/a.txt", Expires: "7d", Password: "hunter22"})
	if err != nil {
		t.Fatal(err)
	}
	if len(secret) < 22 {
		t.Errorf("secret %q carries less than 128 bits", secret)
	}
	b, _ := os.ReadFile(path)
	if strings.Contains(string(b), secret) || strings.Contains(string(b), "hunter22") {
		t.Fatalf("links.json holds the secret or the password: %s", b)
	}
	if !strings.HasPrefix(l.Password, "$argon2id$") {
		t.Errorf("password stored as %q, want an argon2id hash", l.Password)
	}
	got, ok := s.Lookup(secret)
	if !ok || got.ID != l.ID {
		t.Fatalf("Lookup = %+v, %v", got, ok)
	}
	if _, ok := s.Lookup(secret + "x"); ok {
		t.Error("a wrong secret found a link")
	}
	again, err := Open(path, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := again.Lookup(secret); !ok {
		t.Error("link lost after reopening")
	}
}

func TestExpiryPresets(t *testing.T) {
	s, c, _ := open(t)
	for preset, d := range map[string]time.Duration{"1h": time.Hour, "1d": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour} {
		_, l, err := s.Create(Spec{UserID: "u", Path: "a", Expires: preset})
		if err != nil {
			t.Fatal(err)
		}
		if want := c.t.Add(d).Unix(); l.Expires != want {
			t.Errorf("%q expires %d, want %d", preset, l.Expires, want)
		}
	}
	_, never, _ := s.Create(Spec{UserID: "u", Path: "a", Expires: "never"})
	if never.Expires != 0 {
		t.Errorf("never expires at %d", never.Expires)
	}
	if _, _, err := s.Create(Spec{UserID: "u", Path: "a", Expires: "2h"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("2h preset: %v", err)
	}
	if _, _, err := s.Create(Spec{UserID: "u", Path: "a", Limit: -1}); !errors.Is(err, ErrInvalid) {
		t.Errorf("negative limit: %v", err)
	}
}

func TestStateExpiredAndUsedUp(t *testing.T) {
	s, c, _ := open(t)
	_, l, _ := s.Create(Spec{UserID: "u", Path: "a", Expires: "1h", Limit: 1})
	if got := s.State(l); got != Active {
		t.Errorf("new link state %q", got)
	}
	if err := s.Count(l.ID, "ip|a", false); err != nil {
		t.Fatal(err)
	}
	l, _ = s.Get(l.ID)
	if got := s.State(l); got != UsedUp {
		t.Errorf("state after the last download %q", got)
	}
	_, l2, _ := s.Create(Spec{UserID: "u", Path: "a", Expires: "1h"})
	c.t = c.t.Add(time.Hour + time.Second)
	if got := s.State(l2); got != Expired {
		t.Errorf("state after an hour %q", got)
	}
}

func TestCountOncePerDownloadAndRangeResume(t *testing.T) {
	s, c, path := open(t)
	_, l, _ := s.Create(Spec{UserID: "u", Path: "a", Limit: 2})
	if err := s.Count(l.ID, "1.2.3.4|a", false); err != nil {
		t.Fatal(err)
	}
	// Resuming the same download with Range is free, even many times.
	for range 3 {
		if err := s.Count(l.ID, "1.2.3.4|a", true); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := s.Get(l.ID); got.Used != 1 {
		t.Fatalf("used = %d after one download and resumes, want 1", got.Used)
	}
	// A Range request nobody started counts as a new download.
	if err := s.Count(l.ID, "5.6.7.8|a", true); err != nil {
		t.Fatal(err)
	}
	if err := s.Count(l.ID, "9.9.9.9|a", false); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("third download: %v, want ErrUnavailable", err)
	}
	// The download already counted may still resume once the limit is reached.
	if err := s.Count(l.ID, "1.2.3.4|a", true); err != nil {
		t.Errorf("resume after the limit: %v", err)
	}
	// A whole new request from the same client is a new download.
	if err := s.Count(l.ID, "1.2.3.4|a", false); !errors.Is(err, ErrUnavailable) {
		t.Errorf("repeat download past the limit: %v", err)
	}
	// Resumes are remembered for a day.
	c.t = c.t.Add(25 * time.Hour)
	if err := s.Count(l.ID, "1.2.3.4|a", true); !errors.Is(err, ErrUnavailable) {
		t.Errorf("resume a day later: %v", err)
	}
	again, _ := Open(path, c.now)
	if got, _ := again.Get(l.ID); got.Used != 2 {
		t.Errorf("used after reopening = %d, want 2", got.Used)
	}
}

func TestDeleteRevokes(t *testing.T) {
	s, _, _ := open(t)
	secret, l, _ := s.Create(Spec{UserID: "u", Path: "a"})
	if err := s.Delete(l.ID, "someone-else"); !errors.Is(err, ErrNotFound) {
		t.Errorf("another user revoked the link: %v", err)
	}
	if err := s.Delete(l.ID, "u"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Lookup(secret); ok {
		t.Error("revoked link still found")
	}
	if err := s.Count(l.ID, "ip|a", false); !errors.Is(err, ErrUnavailable) {
		t.Errorf("download on a revoked link: %v", err)
	}
}

func TestKillIsPermanent(t *testing.T) {
	s, _, _ := open(t)
	_, l, _ := s.Create(Spec{UserID: "u", Path: "a"})
	s.Sweep(func(Link) string { return Missing })
	l, _ = s.Get(l.ID)
	if got := s.State(l); got != Missing {
		t.Fatalf("state after sweep %q", got)
	}
	s.Sweep(func(Link) string { return "" })
	l, _ = s.Get(l.ID)
	if got := s.State(l); got != Missing {
		t.Errorf("a dead link came back: %q", got)
	}
	if err := s.Count(l.ID, "ip|a", false); !errors.Is(err, ErrUnavailable) {
		t.Errorf("download on a dead link: %v", err)
	}
}

func TestPassCookie(t *testing.T) {
	s, c, _ := open(t)
	_, l, _ := s.Create(Spec{UserID: "u", Path: "a", Password: "pw"})
	_, other, _ := s.Create(Spec{UserID: "u", Path: "a", Password: "pw"})
	v := s.PassCookie(l)
	if !s.CheckPassCookie(l, v) {
		t.Fatal("fresh cookie rejected")
	}
	if s.CheckPassCookie(other, v) {
		t.Error("cookie of one link opens another")
	}
	if s.CheckPassCookie(l, v+"0") {
		t.Error("tampered cookie accepted")
	}
	c.t = c.t.Add(PassTTL + time.Second)
	if s.CheckPassCookie(l, v) {
		t.Error("cookie accepted after it expired")
	}
}
