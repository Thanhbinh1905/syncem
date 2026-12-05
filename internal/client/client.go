// Package client talks to a syncem server over HTTP.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrExists       = errors.New("already exists")
	ErrUnauthorized = errors.New("not logged in or token rejected")
)

// StatusError is any other non-2xx answer.
type StatusError struct {
	Code int
	Msg  string
}

func (e *StatusError) Error() string { return fmt.Sprintf("server answered %d: %s", e.Code, e.Msg) }

// Entry is one item of a folder listing. Name may contain "/" in search results.
type Entry struct {
	Name    string
	Dir     bool
	Size    int64 // bytes, or number of children for a folder
	ModTime time.Time
}

// Kind is what a remote path is.
type Kind int

const (
	Missing Kind = iota
	File
	Dir
)

// Client calls one server with one bearer token.
type Client struct {
	base  *url.URL
	token string
	hc    *http.Client
}

// New parses the server URL. A bare host gets http://.
func New(server, token string, hc *http.Client) (*Client, error) {
	if !strings.Contains(server, "://") {
		server = "http://" + server
	}
	u, err := url.Parse(strings.TrimRight(server, "/"))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("bad server URL %q", server)
	}
	return &Client{base: u, token: token, hc: hc}, nil
}

// Server is the normalized server URL.
func (c *Client) Server() string { return c.base.String() }

// URL is the browser link for a remote path.
func (c *Client) URL(p string, dir bool) string {
	u := *c.base
	u.Path = ""
	return u.String() + escape(p, dir)
}

// Login exchanges a password for a bearer token.
func (c *Client) Login(ctx context.Context, user, password string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL("api/token", false), nil)
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(user, password)
	res, err := c.hc.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusUnauthorized {
		return "", errors.New("wrong user name or password")
	}
	if err := check(res); err != nil {
		return "", err
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("decode token: %w", err)
	}
	return body.Token, nil
}

// Whoami returns the user the token belongs to ("" when the server has no login).
func (c *Client) Whoami(ctx context.Context) (string, error) {
	res, err := c.do(ctx, http.MethodGet, "api/whoami", false, nil, nil)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var body struct {
		User string `json:"user"`
	}
	return body.User, json.NewDecoder(res.Body).Decode(&body)
}

// Stat says whether a remote path is a file, a folder or missing.
func (c *Client) Stat(ctx context.Context, p string) (Kind, error) {
	res, err := c.do(ctx, http.MethodHead, p, false, nil, nil)
	switch {
	case errors.Is(err, ErrNotFound):
		return Missing, nil
	case err != nil:
		return Missing, err
	}
	res.Body.Close()
	if res.StatusCode == http.StatusMovedPermanently {
		return Dir, nil
	}
	if Clean(p) == "" {
		return Dir, nil
	}
	return File, nil
}

// List returns a folder's entries; with query, a recursive name search below it.
// A missing folder returns ErrNotFound.
func (c *Client) List(ctx context.Context, dir, query string) ([]Entry, error) {
	qs := url.Values{"json": {""}}
	if query != "" {
		qs.Set("q", query)
	}
	res, err := c.do(ctx, http.MethodGet, dir, true, qs, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var body struct {
		DirExists bool `json:"dir_exists"`
		Paths     []struct {
			PathType string `json:"path_type"`
			Name     string `json:"name"`
			MTime    int64  `json:"mtime"`
			Size     int64  `json:"size"`
		} `json:"paths"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("decode listing: %w", err)
	}
	if !body.DirExists {
		return nil, ErrNotFound
	}
	out := make([]Entry, 0, len(body.Paths))
	for _, p := range body.Paths {
		out = append(out, Entry{Name: p.Name, Dir: strings.HasSuffix(p.PathType, "Dir"), Size: p.Size, ModTime: time.UnixMilli(p.MTime)})
	}
	return out, nil
}

// Put uploads a file. With noClobber an existing file gives ErrExists.
func (c *Client) Put(ctx context.Context, p string, body io.Reader, size int64, noClobber bool) error {
	h := http.Header{}
	if noClobber {
		h.Set("If-None-Match", "*")
	}
	res, err := c.doBody(ctx, http.MethodPut, p, body, size, h)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// Get downloads a file; the caller closes the body.
func (c *Client) Get(ctx context.Context, p string) (io.ReadCloser, int64, error) {
	res, err := c.do(ctx, http.MethodGet, p, false, nil, nil)
	if err != nil {
		return nil, 0, err
	}
	if res.StatusCode == http.StatusMovedPermanently {
		res.Body.Close()
		return nil, 0, errors.New("is a folder")
	}
	return res.Body, res.ContentLength, nil
}

// Remove deletes a file or folder tree. A missing path gives ErrNotFound.
func (c *Client) Remove(ctx context.Context, p string) error {
	res, err := c.do(ctx, http.MethodDelete, p, false, nil, nil)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// Mkdir creates a folder and its parents. An existing path gives ErrExists.
func (c *Client) Mkdir(ctx context.Context, p string) error {
	res, err := c.do(ctx, "MKCOL", p, true, nil, nil)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

// Move renames src to dst. Without overwrite an existing dst gives ErrExists.
func (c *Client) Move(ctx context.Context, src, dst string, overwrite bool) error {
	h := http.Header{"Destination": {c.URL(dst, false)}, "Overwrite": {"F"}}
	if overwrite {
		h.Set("Overwrite", "T")
	}
	res, err := c.do(ctx, "MOVE", src, false, nil, h)
	if err != nil {
		return err
	}
	return res.Body.Close()
}

func (c *Client) do(ctx context.Context, method, p string, dir bool, qs url.Values, h http.Header) (*http.Response, error) {
	u := c.URL(p, dir)
	if qs != nil {
		u += "?" + strings.ReplaceAll(qs.Encode(), "json=", "json")
	}
	return c.send(ctx, method, u, nil, 0, h)
}

func (c *Client) doBody(ctx context.Context, method, p string, body io.Reader, size int64, h http.Header) (*http.Response, error) {
	return c.send(ctx, method, c.URL(p, false), body, size, h)
}

func (c *Client) send(ctx context.Context, method, u string, body io.Reader, size int64, h http.Header) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.ContentLength = size
	}
	for k, v := range h {
		req.Header[k] = v
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	if err := check(res); err != nil {
		res.Body.Close()
		return nil, err
	}
	return res, nil
}

func check(res *http.Response) error {
	if res.StatusCode < 400 {
		return nil
	}
	msg, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	switch res.StatusCode {
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusConflict, http.StatusPreconditionFailed:
		return ErrExists
	case http.StatusUnauthorized:
		return ErrUnauthorized
	}
	return &StatusError{Code: res.StatusCode, Msg: strings.TrimSpace(string(msg))}
}

// Clean normalizes a remote path: no leading or trailing slash, root is "".
func Clean(p string) string {
	var segs []string
	for _, s := range strings.Split(p, "/") {
		switch s {
		case "", ".":
		case "..":
			if len(segs) > 0 {
				segs = segs[:len(segs)-1]
			}
		default:
			segs = append(segs, s)
		}
	}
	return strings.Join(segs, "/")
}

func escape(p string, dir bool) string {
	p = Clean(p)
	if p == "" {
		return "/"
	}
	segs := strings.Split(p, "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	out := "/" + strings.Join(segs, "/")
	if dir {
		out += "/"
	}
	return out
}
