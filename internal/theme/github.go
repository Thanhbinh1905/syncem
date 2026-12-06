package theme

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// Errors from GitHub.
var (
	ErrRepoNotFound = errors.New("no public GitHub repository by that name")
	ErrRateLimited  = errors.New("GitHub refused: too many requests from this machine, try again in an hour")
	ErrBadRepo      = errors.New("enter a GitHub repository as owner/repo")
)

var (
	ownerPattern  = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	repoPattern   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// ParseRepo accepts owner/repo or a github.com link to a repository.
func ParseRepo(s string) (string, error) {
	s = strings.TrimSpace(s)
	for _, p := range []string{"https://", "http://"} {
		s = strings.TrimPrefix(s, p)
	}
	s = strings.TrimPrefix(s, "www.")
	if rest, ok := strings.CutPrefix(s, "github.com/"); ok {
		s = strings.TrimSuffix(strings.TrimSuffix(rest, "/"), ".git")
	}
	owner, repo, ok := strings.Cut(s, "/")
	if !ok || !ownerPattern.MatchString(owner) || !repoPattern.MatchString(repo) || repo == "." || repo == ".." {
		return "", ErrBadRepo
	}
	return owner + "/" + repo, nil
}

// IDOf is the theme ID of a repository: owner/repo in lower case.
func IDOf(repo string) string { return strings.ToLower(repo) }

// GitHub downloads themes from public GitHub repositories.
type GitHub struct {
	API      string // https://api.github.com
	Codeload string // https://codeload.github.com
	Client   *http.Client
}

// RepoInfo is what the install dialog shows about a repository.
type RepoInfo struct {
	FullName    string `json:"full_name"`
	Description string `json:"description"`
	URL         string `json:"url"`
	Stars       int    `json:"stars"`
	License     string `json:"license,omitempty"`
	Owner       string `json:"owner"`
}

// Candidate is a theme found on GitHub, checked and not installed yet.
type Candidate struct {
	ID      string
	Repo    RepoInfo
	Ref     string // release tag or default branch
	Release bool
	Commit  string
	Bundle  *Bundle
}

// Inspect finds the latest release of a repository, or its default branch,
// pins it to a commit and downloads and checks the theme there.
func (g *GitHub) Inspect(ctx context.Context, input string) (*Candidate, error) {
	repo, err := ParseRepo(input)
	if err != nil {
		return nil, err
	}
	var info struct {
		FullName      string `json:"full_name"`
		Description   string `json:"description"`
		HTMLURL       string `json:"html_url"`
		Stars         int    `json:"stargazers_count"`
		DefaultBranch string `json:"default_branch"`
		License       *struct {
			SPDX string `json:"spdx_id"`
		} `json:"license"`
		Owner struct {
			Login string `json:"login"`
		} `json:"owner"`
	}
	if err := g.getJSON(ctx, "/repos/"+repo, &info); err != nil {
		return nil, err
	}
	if info.FullName == "" || info.DefaultBranch == "" {
		return nil, ErrRepoNotFound
	}
	c := &Candidate{ID: IDOf(info.FullName), Ref: info.DefaultBranch, Repo: RepoInfo{
		FullName: info.FullName, Description: info.Description, URL: info.HTMLURL, Stars: info.Stars, Owner: info.Owner.Login,
	}}
	if info.License != nil && info.License.SPDX != "NOASSERTION" {
		c.Repo.License = info.License.SPDX
	}
	var rel struct {
		Tag string `json:"tag_name"`
	}
	switch err := g.getJSON(ctx, "/repos/"+info.FullName+"/releases/latest", &rel); {
	case err == nil && rel.Tag != "":
		c.Ref, c.Release = rel.Tag, true
	case err != nil && !errors.Is(err, ErrRepoNotFound):
		return nil, err
	}
	sha, err := g.get(ctx, g.API+"/repos/"+info.FullName+"/commits/"+url.PathEscape(c.Ref), "application/vnd.github.sha", 1<<10)
	if err != nil {
		return nil, err
	}
	c.Commit = strings.TrimSpace(string(sha))
	if c.Bundle, err = g.Download(ctx, info.FullName, c.Commit); err != nil {
		return nil, err
	}
	return c, nil
}

// Download fetches and checks the theme at one commit of a repository.
func (g *GitHub) Download(ctx context.Context, repo, commit string) (*Bundle, error) {
	repo, err := ParseRepo(repo)
	if err != nil {
		return nil, err
	}
	if !commitPattern.MatchString(commit) {
		return nil, fmt.Errorf("%q is not a commit", commit)
	}
	data, err := g.get(ctx, g.Codeload+"/"+repo+"/tar.gz/"+commit, "", MaxArchiveSize+1)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxArchiveSize {
		return nil, fail(CodeTooLarge, "", "the archive is over %d MiB", MaxArchiveSize>>20)
	}
	files, err := ReadArchive(bytes.NewReader(data), true)
	if err != nil {
		return nil, err
	}
	return NewBundle(files)
}

func (g *GitHub) getJSON(ctx context.Context, path string, v any) error {
	b, err := g.get(ctx, g.API+path, "application/vnd.github+json", 1<<20)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func (g *GitHub) get(ctx context.Context, u, accept string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "syncem")
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	resp, err := g.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach GitHub: %w", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrRepoNotFound
	case (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) && resp.Header.Get("X-RateLimit-Remaining") == "0":
		return nil, ErrRateLimited
	case resp.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}
