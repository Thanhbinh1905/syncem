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
	"os"
	"slices"
	"strings"
	"time"
)

var (
	ErrNotFound     = errors.New("not found")
	ErrExists       = errors.New("already exists")
	ErrUnauthorized = errors.New("not logged in or token rejected")
	ErrForbidden    = errors.New("not allowed for this user")
	ErrQuota        = errors.New("folder is over its size limit")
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
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") ||
		u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, errors.New("give a server URL with only a host and optional port")
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	noFollow := *hc
	noFollow.CheckRedirect = noRedirect
	return &Client{base: u, token: token, hc: &noFollow}, nil
}

// Server is the normalized server URL.
func (c *Client) Server() string { return c.base.String() }

// URL is the browser link for a remote path.
func (c *Client) URL(p string, dir bool) string {
	u := *c.base
	u.Path = ""
	return u.String() + escape(p, dir)
}

// Login exchanges a password for a bearer token. A member node answers with
// the control's addresses, and the login goes there; the token works on every node.
// The password goes only to the control: the first request carries none.
func (c *Client) Login(ctx context.Context, user, password string) (string, error) {
	return c.LoginNamed(ctx, user, password, "")
}

// LoginNamed exchanges credentials for a token with the supplied session name.
func (c *Client) LoginNamed(ctx context.Context, user, password, name string) (string, error) {
	if name == "" {
		host, _ := os.Hostname()
		name = "CLI · " + host
	}
	res, err := c.tokenRequest(ctx, c.Server(), "", "", name)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusConflict {
		return c.login(ctx, c.Server(), user, password, name)
	}
	var body struct {
		ControlURLs []string `json:"control_urls"`
	}
	if json.NewDecoder(res.Body).Decode(&body) != nil || len(body.ControlURLs) == 0 {
		return "", errors.New("this machine cannot log you in and did not say where its control is")
	}
	var errs []string
	for _, u := range body.ControlURLs {
		tok, err := c.login(ctx, u, user, password, name)
		if err == nil {
			return tok, nil
		}
		if errors.Is(err, errBadLogin) {
			return "", err
		}
		errs = append(errs, u+": "+err.Error())
	}
	return "", fmt.Errorf("cannot reach the control: %s", strings.Join(errs, "; "))
}

// RevokeToken ends this client's bearer session, if still valid.
func (c *Client) RevokeToken(ctx context.Context) error {
	res, err := c.send(ctx, http.MethodDelete, c.Server()+"/api/token", nil, 0, http.Header{"X-Syncem": {"1"}})
	if errors.Is(err, ErrUnauthorized) {
		return nil
	}
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return &StatusError{Code: res.StatusCode, Msg: "expected token revocation"}
	}
	return nil
}

var errBadLogin = errors.New("wrong user name or password")

func (c *Client) tokenRequest(ctx context.Context, server, user, password, name string) (*http.Response, error) {
	u := strings.TrimRight(server, "/") + "/api/token?name=" + url.QueryEscape(name)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, nil)
	if err != nil {
		return nil, err
	}
	if user != "" {
		req.SetBasicAuth(user, password)
	}
	return c.hc.Do(req)
}

func (c *Client) login(ctx context.Context, server, user, password, name string) (string, error) {
	res, err := c.tokenRequest(ctx, server, user, password, name)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusUnauthorized:
		return "", errBadLogin
	case http.StatusConflict:
		return "", errors.New("not the control")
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

type Scope struct {
	NodeID string `json:"node_id"`
	Path   string `json:"path"`
	Access string `json:"access"`
}

type Account struct {
	Name    string  `json:"name"`
	Scopes  []Scope `json:"scopes"`
	Expires int64   `json:"expires"`
}

func (c *Client) Account(ctx context.Context) (Account, error) {
	res, err := c.send(ctx, http.MethodGet, c.URL("", false)+"api/me", nil, 0, nil)
	if err != nil {
		return Account{}, err
	}
	defer res.Body.Close()
	var body struct {
		Account
		Scope *Scope `json:"scope"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return Account{}, fmt.Errorf("decode account: %w", err)
	}
	if len(body.Scopes) == 0 && body.Scope != nil {
		body.Scopes = []Scope{*body.Scope}
	}
	return body.Account, nil
}

// Whoami returns the user and any folder scopes of the current token.
func (c *Client) Whoami(ctx context.Context) (string, []Scope, error) {
	a, err := c.Account(ctx)
	return a.Name, a.Scopes, err
}

// Addr is one way to reach a node.
type Addr struct {
	URL  string `json:"url"`
	Kind string `json:"kind"`
}

// Node is a machine of the cluster the user may see.
type Node struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Addrs   []Addr `json:"addrs"`
	Self    bool   `json:"self"`
	Control bool   `json:"control"`
	Online  *bool  `json:"online,omitempty"` // sent by the control only
}

// Nodes lists the machines the user may see, as the server knows them.
func (c *Client) Nodes(ctx context.Context) ([]Node, error) {
	result, err := c.directory(ctx)
	return result.Nodes, err
}

type directory struct {
	Nodes       []Node   `json:"nodes"`
	Self        string   `json:"self"`
	Control     string   `json:"control"`
	ControlURLs []string `json:"control_urls"`
}

func (c *Client) directory(ctx context.Context) (directory, error) {
	res, err := c.send(ctx, http.MethodGet, c.URL("", false)+"api/nodes", nil, 0, nil)
	if err != nil {
		return directory{}, err
	}
	defer res.Body.Close()
	var body directory
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		return directory{}, fmt.Errorf("decode nodes: %w", err)
	}
	return body, nil
}

func (c *Client) Controls(ctx context.Context) ([]string, error) {
	result, err := c.directory(ctx)
	if err != nil || len(result.ControlURLs) != 0 {
		return result.ControlURLs, err
	}
	for _, n := range result.Nodes {
		if n.Control {
			for _, a := range n.Addrs {
				result.ControlURLs = append(result.ControlURLs, a.URL)
			}
			break
		}
	}
	return result.ControlURLs, nil
}

// ErrNoNode means no machine has that name.
var ErrNoNode = errors.New("no machine with that name")

// Probe asks an address which node answers and how long it took.
func (c *Client) Probe(ctx context.Context, addr string) (string, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(addr, "/")+"/__syncem/ping", nil)
	if err != nil {
		return "", 0, err
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer res.Body.Close()
	var body struct {
		Node string `json:"node"`
	}
	if res.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&body) != nil {
		return "", 0, fmt.Errorf("unexpected answer %s", res.Status)
	}
	return body.Node, time.Since(start), nil
}

// ForNode returns a client for the named machine (by name or ID, any case),
// using its first address that answers.
func (c *Client) ForNode(ctx context.Context, name string) (*Client, Node, error) {
	nodes, err := c.Nodes(ctx)
	if err != nil {
		return nil, Node{}, err
	}
	n, ok := FindNode(nodes, name)
	if !ok {
		return nil, Node{}, fmt.Errorf("%w: %s", ErrNoNode, name)
	}
	return c.forNode(ctx, n)
}

// FindNode matches an exact ID first, then a case-insensitive name.
func FindNode(nodes []Node, name string) (Node, bool) {
	var named Node
	for _, n := range nodes {
		if n.ID == name {
			return n, true
		}
		if strings.EqualFold(n.Name, name) {
			named = n
		}
	}
	return named, named.ID != ""
}

// ForControl returns a client for the control and its advertised addresses.
func (c *Client) ForControl(ctx context.Context) (*Client, Node, error) {
	view, err := c.directory(ctx)
	if err != nil {
		return nil, Node{}, err
	}
	if view.Control == "" {
		return nil, Node{}, fmt.Errorf("%w: control", ErrNoNode)
	}
	n := Node{ID: view.Control, Name: "control", Self: view.Control == view.Self, Control: true}
	for _, node := range view.Nodes {
		if node.ID == view.Control {
			n = node
			break
		}
	}
	for _, u := range view.ControlURLs {
		if !slices.ContainsFunc(n.Addrs, func(a Addr) bool { return a.URL == u }) {
			n.Addrs = append(n.Addrs, Addr{URL: u})
		}
	}
	if !n.Self && len(n.Addrs) == 0 {
		return nil, Node{}, ErrForbidden
	}
	return c.forNode(ctx, n)
}

func (c *Client) forNode(ctx context.Context, n Node) (*Client, Node, error) {
	if n.Self {
		return c, n, nil
	}
	var errs []string
	for _, a := range n.Addrs {
		id, _, err := c.Probe(ctx, a.URL)
		if err == nil && id == n.ID {
			nc, err := New(a.URL, c.token, c.hc)
			return nc, n, err
		}
		if err == nil {
			err = errors.New("reaches another machine")
		}
		errs = append(errs, a.URL+": "+err.Error())
	}
	return nil, n, fmt.Errorf("machine %s is offline or unreachable (%s)", n.Name, strings.Join(errs, "; "))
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
	case http.StatusForbidden:
		return ErrForbidden
	case http.StatusInsufficientStorage:
		return ErrQuota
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

// ErrNoPublicAddress means the machine has no address outsiders can open, so it cannot make a public link.
var ErrNoPublicAddress = errors.New("this machine has no address outsiders can open")

// Link is a public link as the server lists it.
type Link struct {
	ID       string `json:"id"`
	UserName string `json:"user_name"`
	Path     string `json:"path"`
	Dir      bool   `json:"dir"`
	Created  int64  `json:"created"`
	Expires  int64  `json:"expires,omitempty"`
	Limit    int64  `json:"limit,omitempty"`
	Used     int64  `json:"used"`
	Password bool   `json:"password"`
	State    string `json:"state"`
}

// LinkSpec is what a new public link should allow.
type LinkSpec struct {
	Path     string `json:"path"`
	Expires  string `json:"expires,omitempty"`
	Limit    int64  `json:"limit,omitempty"`
	Password string `json:"password,omitempty"`
}

// NewLink is a link just created; its URL is shown only once.
type NewLink struct {
	Link Link   `json:"link"`
	URL  string `json:"url"`
	URLs []Addr `json:"urls"`
}

// CreateLink makes a public link to a file or folder on this machine.
func (c *Client) CreateLink(ctx context.Context, spec LinkSpec) (NewLink, error) {
	var out NewLink
	if err := c.api(ctx, http.MethodPost, "api/links", spec, &out); err != nil {
		return NewLink{}, err
	}
	return out, nil
}

// Links lists the user's public links on this machine; all lists everyone's, for an admin.
func (c *Client) Links(ctx context.Context, all bool) ([]Link, error) {
	u := "api/links"
	if all {
		u += "?all"
	}
	var out struct {
		Links []Link `json:"links"`
	}
	if err := c.api(ctx, http.MethodGet, u, nil, &out); err != nil {
		return nil, err
	}
	return out.Links, nil
}

// RevokeLink deletes a public link.
func (c *Client) RevokeLink(ctx context.Context, id string) error {
	return c.api(ctx, http.MethodDelete, "api/links/"+url.PathEscape(id), nil, nil)
}

// Grant is one folder a user may open, as the control keeps it.
type Grant struct {
	NodeID string `json:"node_id"`
	Path   string `json:"path"`
	Access string `json:"access"`
	Quota  int64  `json:"quota,omitempty"`
	Links  bool   `json:"links,omitempty"`
}

// User is an account with its grants, for admins.
type User struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Role   string  `json:"role"`
	Grants []Grant `json:"grants"`
}

// Users lists the accounts. Admins only, on the control.
func (c *Client) Users(ctx context.Context) ([]User, error) {
	var out struct {
		Users []User `json:"users"`
	}
	if err := c.api(ctx, http.MethodGet, "api/admin/users", nil, &out); err != nil {
		return nil, err
	}
	return out.Users, nil
}

// SetGrants replaces a user's grants. Admins only, on the control.
func (c *Client) SetGrants(ctx context.Context, userID string, grants []Grant) error {
	return c.api(ctx, http.MethodPut, "api/admin/users/"+url.PathEscape(userID)+"/grants", map[string]any{"grants": grants}, nil)
}

// Manage calls a management endpoint and returns its response fields.
// A successful empty response is reported as {"ok":true}.
func (c *Client) Manage(ctx context.Context, method, endpoint string, in any) (map[string]any, error) {
	var out map[string]any
	if err := c.api(ctx, method, endpoint, in, &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = map[string]any{"ok": true}
	}
	return out, nil
}

// api calls a JSON endpoint and turns its {"error"} answer into an error.
func (c *Client) api(ctx context.Context, method, p string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = strings.NewReader(string(b))
	}
	req, err := http.NewRequestWithContext(ctx, method, c.URL("", false)+p, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-Syncem", "1")
	req.Header.Set("Content-Type", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 400 {
		var e struct{ Error, Code string }
		_ = json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&e)
		var kind error
		switch {
		case e.Code == "no_public_address":
			kind = ErrNoPublicAddress
		case res.StatusCode == http.StatusNotFound:
			kind = ErrNotFound
		case res.StatusCode == http.StatusUnauthorized:
			kind = ErrUnauthorized
		case res.StatusCode == http.StatusForbidden:
			kind = ErrForbidden
		default:
			return &StatusError{Code: res.StatusCode, Msg: e.Error}
		}
		if e.Error == "" {
			return kind
		}
		return fmt.Errorf("%w: %s", kind, e.Error)
	}
	if out == nil || res.StatusCode == http.StatusNoContent {
		return nil
	}
	dec := json.NewDecoder(res.Body)
	dec.UseNumber()
	return dec.Decode(out)
}
