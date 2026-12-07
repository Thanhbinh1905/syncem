package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/Thanhbinh1905/syncem/internal/client"
)

// The operations behind both the text commands and `syncem axi`. Each returns a
// result whose JSON form is the --json output and the axi envelope payload.

// Conflict policies for push and pull when the target name is taken.
const (
	IfExistsRename    = "rename"    // keep both: "a.txt" becomes "a (1).txt"
	IfExistsOverwrite = "overwrite" // replace
	IfExistsSkip      = "skip"      // leave the existing file, report it as skipped
	IfExistsFail      = "fail"      // stop with an error
)

func checkPolicy(p string) (string, error) {
	switch p {
	case "":
		return IfExistsRename, nil
	case IfExistsRename, IfExistsOverwrite, IfExistsSkip, IfExistsFail:
		return p, nil
	}
	return "", usageError{fmt.Sprintf("if_exists must be rename, overwrite, skip or fail, not %q", p)}
}

type entryJSON struct {
	Name     string    `json:"name"`
	Type     string    `json:"type"` // file or folder
	Size     int64     `json:"size"` // bytes, or number of items for a folder
	Modified time.Time `json:"modified"`
	URL      string    `json:"url"`
}

type lsResult struct {
	Folder    string      `json:"folder"`
	Query     string      `json:"query,omitempty"`
	Total     int         `json:"total"`
	Folders   int         `json:"folders"`
	Files     int         `json:"files"`
	Bytes     int64       `json:"bytes"`
	Truncated bool        `json:"truncated"`
	Entries   []entryJSON `json:"entries"`
}

func opLs(ctx context.Context, c *client.Client, dir, query string, limit int) (lsResult, error) {
	dir = client.Clean(dir)
	entries, err := c.List(ctx, dir, query)
	if errors.Is(err, client.ErrNotFound) {
		return lsResult{}, fmt.Errorf("folder /%s: %w", dir, err)
	}
	if err != nil {
		return lsResult{}, err
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Dir != entries[j].Dir {
			return entries[i].Dir
		}
		return entries[i].ModTime.After(entries[j].ModTime)
	})
	r := lsResult{Folder: "/" + dir, Query: query, Total: len(entries), Entries: []entryJSON{}}
	for _, e := range entries {
		if e.Dir {
			r.Folders++
		} else {
			r.Files++
			r.Bytes += e.Size
		}
	}
	if limit > 0 && len(entries) > limit {
		entries = entries[:limit]
		r.Truncated = true
	}
	for _, e := range entries {
		r.Entries = append(r.Entries, entryJSON{e.Name, kindName(e.Dir), e.Size, e.ModTime, c.URL(path.Join(dir, e.Name), e.Dir)})
	}
	return r, nil
}

// source is one thing to upload.
type source struct {
	remote string
	size   int64
	open   func() (io.ReadCloser, error)
}

func fileSource(local, remote string, size int64) source {
	return source{remote: remote, size: size, open: func() (io.ReadCloser, error) { return os.Open(local) }}
}

func bytesSource(remote string, b []byte) source {
	return source{remote: remote, size: int64(len(b)), open: func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(b)), nil }}
}

// localSources expands local files and folders into uploads under folder `to`.
func localSources(paths []string, to, name string) ([]source, error) {
	to = client.Clean(to)
	var out []source
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			return nil, usageError{err.Error()}
		}
		if !info.IsDir() {
			base := filepath.Base(p)
			if name != "" {
				base = name
			}
			out = append(out, fileSource(p, path.Join(to, base), info.Size()))
			continue
		}
		base := filepath.Base(filepath.Clean(p))
		err = filepath.WalkDir(p, func(fp string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			rel, _ := filepath.Rel(p, fp)
			info, err := d.Info()
			if err != nil {
				return err
			}
			out = append(out, fileSource(fp, path.Join(to, base, filepath.ToSlash(rel)), info.Size()))
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

type pushedJSON struct {
	Path        string `json:"path"`
	Size        int64  `json:"size"`
	URL         string `json:"url"`
	RenamedFrom string `json:"renamed_from,omitempty"`
}

type pushResult struct {
	Uploaded []pushedJSON `json:"uploaded"`
	Skipped  []string     `json:"skipped"`
	Bytes    int64        `json:"bytes"`
	Folder   string       `json:"folder_url"`
}

func opPush(ctx context.Context, c *client.Client, srcs []source, policy string) (pushResult, error) {
	r := pushResult{Uploaded: []pushedJSON{}, Skipped: []string{}}
	if len(srcs) == 0 {
		return r, usageError{"nothing to upload"}
	}
	for _, s := range srcs {
		if client.Clean(s.remote) == "" {
			return r, usageError{"upload needs a file name"}
		}
		final, skipped, err := upload(ctx, c, s, policy)
		if err != nil {
			return r, fmt.Errorf("upload %s: %w", s.remote, err)
		}
		if skipped {
			r.Skipped = append(r.Skipped, client.Clean(s.remote))
			continue
		}
		item := pushedJSON{Path: final, Size: s.size, URL: c.URL(final, false)}
		if final != client.Clean(s.remote) {
			item.RenamedFrom = client.Clean(s.remote)
		}
		r.Uploaded = append(r.Uploaded, item)
		r.Bytes += s.size
	}
	r.Folder = c.URL(path.Dir(client.Clean(srcs[0].remote)), true)
	return r, nil
}

func upload(ctx context.Context, c *client.Client, s source, policy string) (string, bool, error) {
	want := client.Clean(s.remote)
	put := func(name string, noClobber bool) error {
		body, err := s.open()
		if err != nil {
			return err
		}
		defer body.Close()
		return c.Put(ctx, name, body, s.size, noClobber)
	}
	switch policy {
	case IfExistsOverwrite:
		return want, false, put(want, false)
	case IfExistsFail, IfExistsSkip:
		err := put(want, true)
		if errors.Is(err, client.ErrExists) && policy == IfExistsSkip {
			return want, true, nil
		}
		return want, false, err
	}
	for n := 0; n < 1000; n++ {
		name := numbered(want, n)
		// Check first so a taken name does not cost a full upload; the
		// If-None-Match upload still guards against a race.
		if kind, err := c.Stat(ctx, name); err != nil {
			return "", false, err
		} else if kind != client.Missing {
			continue
		}
		err := put(name, true)
		if errors.Is(err, client.ErrExists) {
			continue
		}
		return name, false, err
	}
	return "", false, errors.New("no free name")
}

// numbered turns "dir/a.txt" into "dir/a (n).txt".
func numbered(p string, n int) string {
	if n == 0 {
		return p
	}
	dir, base := path.Split(p)
	ext := path.Ext(base)
	if ext == base {
		ext = ""
	}
	return dir + strings.TrimSuffix(base, ext) + " (" + strconv.Itoa(n) + ")" + ext
}

type pulledJSON struct {
	Remote string `json:"remote"`
	Local  string `json:"local"`
	Size   int64  `json:"size"`
}

type pullResult struct {
	Downloaded []pulledJSON `json:"downloaded"`
	Skipped    []string     `json:"skipped"`
	Bytes      int64        `json:"bytes"`
}

// opPull downloads remote files and folders into the local folder `to`.
func opPull(ctx context.Context, c *client.Client, remotes []string, to, policy string) (pullResult, error) {
	r := pullResult{Downloaded: []pulledJSON{}, Skipped: []string{}}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return r, err
	}
	for _, raw := range remotes {
		rel := client.Clean(raw)
		kind, err := c.Stat(ctx, rel)
		if err != nil {
			return r, err
		}
		switch kind {
		case client.Missing:
			return r, fmt.Errorf("%s: %w", rel, client.ErrNotFound)
		case client.File:
			if err := pullFile(ctx, c, rel, filepath.Join(to, path.Base(rel)), policy, &r); err != nil {
				return r, err
			}
		case client.Dir:
			base := path.Base(rel)
			if rel == "" {
				base = "syncem"
			}
			if err := pullDir(ctx, c, rel, filepath.Join(to, base), policy, &r); err != nil {
				return r, err
			}
		}
	}
	return r, nil
}

func pullDir(ctx context.Context, c *client.Client, rel, local, policy string, r *pullResult) error {
	entries, err := c.List(ctx, rel, "")
	if err != nil {
		return fmt.Errorf("list %s: %w", rel, err)
	}
	if err := os.MkdirAll(local, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		child := path.Join(rel, e.Name)
		if e.Dir {
			err = pullDir(ctx, c, child, filepath.Join(local, e.Name), policy, r)
		} else {
			err = pullFile(ctx, c, child, filepath.Join(local, e.Name), policy, r)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func pullFile(ctx context.Context, c *client.Client, rel, local, policy string, r *pullResult) error {
	target := local
	if _, err := os.Lstat(local); err == nil {
		switch policy {
		case IfExistsSkip:
			r.Skipped = append(r.Skipped, local)
			return nil
		case IfExistsFail:
			return fmt.Errorf("%s exists locally; set if_exists to rename, overwrite or skip", local)
		case IfExistsRename:
			for n := 1; ; n++ {
				target = filepath.FromSlash(numbered(filepath.ToSlash(local), n))
				if _, err := os.Lstat(target); err != nil {
					break
				}
			}
		}
	}
	body, _, err := c.Get(ctx, rel)
	if err != nil {
		return fmt.Errorf("download %s: %w", rel, err)
	}
	defer body.Close()
	tmp, err := os.CreateTemp(filepath.Dir(target), ".syncem-pull-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, body)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("download %s: %w", rel, err)
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return err
	}
	r.Downloaded = append(r.Downloaded, pulledJSON{Remote: rel, Local: target, Size: n})
	r.Bytes += n
	return nil
}

// maxInline caps a file returned inside an axi envelope.
const maxInline = 8 << 20

type inlineResult struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Text   string `json:"text,omitempty"`
	Base64 []byte `json:"base64,omitempty"`
}

func opRead(ctx context.Context, c *client.Client, rel string) (inlineResult, error) {
	rel = client.Clean(rel)
	body, _, err := c.Get(ctx, rel)
	if err != nil {
		return inlineResult{}, fmt.Errorf("%s: %w", rel, err)
	}
	defer body.Close()
	b, err := io.ReadAll(io.LimitReader(body, maxInline+1))
	if err != nil {
		return inlineResult{}, err
	}
	if len(b) > maxInline {
		return inlineResult{}, usageError{fmt.Sprintf("%s is over %s; pull it to a folder instead", rel, humanSize(maxInline))}
	}
	r := inlineResult{Path: rel, Size: int64(len(b))}
	if utf8.Valid(b) {
		r.Text = string(b)
	} else {
		r.Base64 = b
	}
	return r, nil
}

type rmResult struct {
	Deleted []string `json:"deleted"`
	Absent  []string `json:"absent"`
}

func opRm(ctx context.Context, c *client.Client, paths []string) (rmResult, error) {
	r := rmResult{Deleted: []string{}, Absent: []string{}}
	if len(paths) == 0 {
		return r, usageError{"give at least one path"}
	}
	for _, p := range paths {
		rel := client.Clean(p)
		if rel == "" {
			return r, usageError{"refusing to delete the shared folder itself"}
		}
		switch err := c.Remove(ctx, rel); {
		case errors.Is(err, client.ErrNotFound):
			r.Absent = append(r.Absent, rel)
		case err != nil:
			return r, fmt.Errorf("delete %s: %w", rel, err)
		default:
			r.Deleted = append(r.Deleted, rel)
		}
	}
	return r, nil
}

type mkdirResult struct {
	Folder string `json:"folder"`
	State  string `json:"state"` // created or exists
	URL    string `json:"url"`
}

func opMkdir(ctx context.Context, c *client.Client, p string) (mkdirResult, error) {
	rel := client.Clean(p)
	if rel == "" {
		return mkdirResult{}, usageError{"give a folder path"}
	}
	r := mkdirResult{Folder: rel, State: "created", URL: c.URL(rel, true)}
	if err := c.Mkdir(ctx, rel); errors.Is(err, client.ErrExists) {
		if kind, _ := c.Stat(ctx, rel); kind != client.Dir {
			return r, fmt.Errorf("%s is a file: %w", rel, client.ErrExists)
		}
		r.State = "exists"
	} else if err != nil {
		return r, err
	}
	return r, nil
}

type mvResult struct {
	From string `json:"from"`
	To   string `json:"to"`
	URL  string `json:"url"`
}

// opMv moves from to to; a to ending in "/" moves into that folder.
func opMv(ctx context.Context, c *client.Client, from, to string, overwrite bool) (mvResult, error) {
	src := client.Clean(from)
	dst := client.Clean(to)
	if src == "" {
		return mvResult{}, usageError{"cannot move the shared folder itself"}
	}
	if strings.HasSuffix(to, "/") || dst == "" {
		dst = path.Join(dst, path.Base(src))
	}
	if err := c.Move(ctx, src, dst, overwrite); err != nil {
		if errors.Is(err, client.ErrExists) {
			return mvResult{}, fmt.Errorf("%s: %w (set overwrite to replace it)", dst, err)
		}
		return mvResult{}, fmt.Errorf("move %s: %w", src, err)
	}
	kind, _ := c.Stat(ctx, dst)
	return mvResult{From: src, To: dst, URL: c.URL(dst, kind == client.Dir)}, nil
}

type urlResult struct {
	Path string `json:"path"`
	Type string `json:"type"`
	URL  string `json:"url"`
}

func opURL(ctx context.Context, c *client.Client, p string) (urlResult, error) {
	rel := client.Clean(p)
	kind, err := c.Stat(ctx, rel)
	if err != nil {
		return urlResult{}, err
	}
	if kind == client.Missing {
		return urlResult{}, fmt.Errorf("/%s: %w", rel, client.ErrNotFound)
	}
	return urlResult{Path: "/" + rel, Type: kindName(kind == client.Dir), URL: c.URL(rel, kind == client.Dir)}, nil
}

func kindName(dir bool) string {
	if dir {
		return "folder"
	}
	return "file"
}

type nodeResult struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Self     bool          `json:"self"`
	Control  bool          `json:"control"`
	Online   *bool         `json:"online,omitempty"` // whether it reports to the control; known only when logged in to the control
	Addrs    []client.Addr `json:"addrs"`
	Best     string        `json:"reachable_at,omitempty"` // the fastest address that answered, "" when offline
	BestKind string        `json:"reachable_kind,omitempty"`
	Ms       int64         `json:"ms,omitempty"`
}

type nodesResult struct {
	Nodes []nodeResult `json:"nodes"`
}

// opNodes lists the machines and probes each address from here.
func opNodes(ctx context.Context, c *client.Client) (nodesResult, error) {
	nodes, err := c.Nodes(ctx)
	if err != nil {
		return nodesResult{}, err
	}
	out := nodesResult{Nodes: make([]nodeResult, len(nodes))}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i, n := range nodes {
		out.Nodes[i] = nodeResult{ID: n.ID, Name: n.Name, Self: n.Self, Control: n.Control, Online: n.Online, Addrs: n.Addrs}
		if out.Nodes[i].Addrs == nil {
			out.Nodes[i].Addrs = []client.Addr{}
		}
		if n.Self {
			out.Nodes[i].Best, out.Nodes[i].BestKind = c.Server(), "current"
			continue
		}
		for _, a := range n.Addrs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				id, d, err := c.Probe(ctx, a.URL)
				if err != nil || id != n.ID {
					return
				}
				mu.Lock()
				defer mu.Unlock()
				r := &out.Nodes[i]
				if r.Best == "" || d.Milliseconds() < r.Ms {
					r.Best, r.BestKind, r.Ms = a.URL, a.Kind, d.Milliseconds()
				}
			}()
		}
	}
	wg.Wait()
	return out, nil
}
