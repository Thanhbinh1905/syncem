package theme

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseRepo(t *testing.T) {
	for in, want := range map[string]string{
		"octo/syncem-theme":                         "octo/syncem-theme",
		" Octo/Syncem-Theme ":                       "Octo/Syncem-Theme",
		"https://github.com/octo/syncem-theme":      "octo/syncem-theme",
		"github.com/octo/syncem-theme.git":          "octo/syncem-theme",
		"https://github.com/octo/syncem_theme.v2/":  "octo/syncem_theme.v2",
		"https://www.github.com/octo/syncem-theme/": "octo/syncem-theme",
	} {
		if got, err := ParseRepo(in); err != nil || got != want {
			t.Errorf("ParseRepo(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, in := range []string{"", "octo", "octo/", "/repo", "octo/repo/tree/main", "-octo/repo", "octo/..", "octo/re po", "https://gitlab.com/octo/repo", "octo/repo?x=1"} {
		if got, err := ParseRepo(in); err == nil {
			t.Errorf("ParseRepo(%q) = %q, want an error", in, got)
		}
	}
}

// fakeGitHub serves the three API calls and the archive download.
func fakeGitHub(t *testing.T, release string, archive []byte) *GitHub {
	t.Helper()
	const sha = "0123456789abcdef0123456789abcdef01234567"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/octo/syncem-theme", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("no User-Agent")
		}
		w.Write([]byte(`{"full_name": "octo/syncem-theme", "description": "A test theme", "html_url": "https://github.com/octo/syncem-theme",
			"stargazers_count": 42, "default_branch": "main", "license": {"spdx_id": "MIT"}, "owner": {"login": "octo"}}`))
	})
	mux.HandleFunc("GET /repos/octo/syncem-theme/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		if release == "" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"tag_name": "` + release + `"}`))
	})
	mux.HandleFunc("GET /repos/octo/syncem-theme/commits/{ref}", func(w http.ResponseWriter, r *http.Request) {
		want := "main"
		if release != "" {
			want = release
		}
		if r.PathValue("ref") != want || r.Header.Get("Accept") != "application/vnd.github.sha" {
			t.Errorf("commit lookup for %q with Accept %q", r.PathValue("ref"), r.Header.Get("Accept"))
		}
		w.Write([]byte(sha))
	})
	mux.HandleFunc("GET /octo/syncem-theme/tar.gz/{sha}", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("sha") != sha {
			t.Errorf("downloaded %s", r.PathValue("sha"))
		}
		w.Write(archive)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &GitHub{API: srv.URL, Codeload: srv.URL, Client: srv.Client()}
}

func TestInspectUsesLatestRelease(t *testing.T) {
	gh := fakeGitHub(t, "v1.2.0", tarGz(t, githubTheme()...))
	c, err := gh.Inspect(context.Background(), "https://github.com/octo/syncem-theme")
	if err != nil {
		t.Fatal(err)
	}
	if c.ID != "octo/syncem-theme" || c.Ref != "v1.2.0" || !c.Release || c.Commit != "0123456789abcdef0123456789abcdef01234567" {
		t.Fatalf("candidate = %+v", c)
	}
	if c.Repo.Stars != 42 || c.Repo.Description != "A test theme" || c.Repo.License != "MIT" || c.Repo.URL != "https://github.com/octo/syncem-theme" {
		t.Fatalf("repo = %+v", c.Repo)
	}
	if c.Bundle.Manifest.Name != "Test" {
		t.Fatalf("manifest = %+v", c.Bundle.Manifest)
	}
	b, err := gh.Download(context.Background(), "octo/syncem-theme", c.Commit)
	if err != nil || b.Hash != c.Bundle.Hash {
		t.Fatalf("Download = %v, %v", b, err)
	}
}

func TestInspectFallsBackToDefaultBranch(t *testing.T) {
	gh := fakeGitHub(t, "", tarGz(t, githubTheme()...))
	c, err := gh.Inspect(context.Background(), "octo/syncem-theme")
	if err != nil {
		t.Fatal(err)
	}
	if c.Ref != "main" || c.Release {
		t.Fatalf("candidate = %+v", c)
	}
}

func TestInspectRejectsBadThemes(t *testing.T) {
	gh := fakeGitHub(t, "", tarGz(t, githubTheme(entry{name: "repo-abc/build.js", body: []byte("x")})...))
	_, err := gh.Inspect(context.Background(), "octo/syncem-theme")
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeScript {
		t.Fatalf("err = %v, want %s", err, CodeScript)
	}
}

func TestInspectUnknownRepo(t *testing.T) {
	gh := fakeGitHub(t, "", nil)
	if _, err := gh.Inspect(context.Background(), "octo/nothing"); !errors.Is(err, ErrRepoNotFound) {
		t.Fatalf("err = %v", err)
	}
	if _, err := gh.Download(context.Background(), "octo/syncem-theme", "main"); err == nil || !strings.Contains(err.Error(), "commit") {
		t.Fatalf("Download of a branch name: %v", err)
	}
}
