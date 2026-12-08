package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/client"
)

// Public links: share makes one, links lists them, unshare revokes one, and
// link-option lets an admin allow a user to make them under a grant.

var expiries = []string{"1h", "1d", "7d", "30d", "never"}

// hintError carries next steps for one failure.
type hintError struct {
	err   error
	hints []string
}

func (e hintError) Error() string { return e.err.Error() }
func (e hintError) Unwrap() error { return e.err }

func (a *App) share(ctx context.Context, args []string, jsonOut bool) error {
	fs := flag.NewFlagSet("share", flag.ContinueOnError)
	expires := fs.String("expires", "7d", "")
	limit := fs.Int64("limit", 0, "")
	stdin := fs.Bool("password-stdin", false, "")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageError{"give one file or folder"}
	}
	if !contains(expiries, *expires) {
		return usageError{"--expires must be one of " + strings.Join(expiries, ", ")}
	}
	if *limit < 0 {
		return usageError{"--limit must be 0 (no limit) or more"}
	}
	spec := client.LinkSpec{Expires: *expires, Limit: *limit}
	if *stdin {
		line, err := bufio.NewReader(a.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return fmt.Errorf("read password from stdin: %w", err)
		}
		if spec.Password = strings.TrimRight(line, "\r\n"); spec.Password == "" {
			return usageError{"the password on stdin is empty"}
		}
	}
	target := pos[0]
	c, err := a.target(ctx, &target)
	if err != nil {
		return err
	}
	spec.Path = "/" + client.Clean(target)
	r, err := c.CreateLink(ctx, spec)
	switch {
	case errors.Is(err, client.ErrNoPublicAddress):
		return hintError{err, []string{"An admin gives this machine an own domain, a relay or Tailscale Funnel on the Access page: " + c.URL("", false) + "__syncem/manage#access-relay"}}
	case errors.Is(err, client.ErrForbidden):
		return hintError{err, []string{"Ask an admin to run `syncem link-option <you> <folder> on`, or to turn on Public links for the folder on the Users page"}}
	case err != nil:
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, r)
		return nil
	}
	p := printer{a.Stdout}
	p.kv("url", r.URL)
	p.kv("id", r.Link.ID)
	p.kv("path", "/"+r.Link.Path)
	p.kv("expires", linkExpiry(r.Link))
	p.kv("downloads", linkDownloads(r.Link))
	p.kv("password", yesNo(r.Link.Password))
	p.help("The URL is shown only once: send it now", "Run `syncem links` to see downloads, `syncem unshare "+r.Link.ID+"` to revoke")
	return nil
}

func (a *App) links(ctx context.Context, args []string, jsonOut bool) error {
	fs := flag.NewFlagSet("links", flag.ContinueOnError)
	all := fs.Bool("all", false, "")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageError{"links takes no arguments"}
	}
	c, err := a.target(ctx)
	if err != nil {
		return err
	}
	list, err := c.Links(ctx, *all)
	if err != nil {
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, map[string]any{"links": list})
		return nil
	}
	cols := []string{"id", "path", "state", "downloads", "expires", "password"}
	if *all {
		cols = append(cols, "owner")
	}
	rows := make([][]string, 0, len(list))
	for _, l := range list {
		row := []string{l.ID, "/" + l.Path, l.State, linkDownloads(l), linkExpiry(l), yesNo(l.Password)}
		if *all {
			row = append(row, l.UserName)
		}
		rows = append(rows, row)
	}
	label := "links"
	if len(list) == 0 {
		label = "links (none on this machine)"
	}
	printer{a.Stdout}.table(label, cols, rows)
	if len(list) == 0 {
		printer{a.Stdout}.help("Run `syncem share <path>` to make one")
	}
	return nil
}

func (a *App) unshare(ctx context.Context, args []string, jsonOut bool) error {
	pos, err := parse(flag.NewFlagSet("unshare", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageError{"give one link id, from `syncem links`"}
	}
	c, err := a.target(ctx)
	if err != nil {
		return err
	}
	if err := c.RevokeLink(ctx, pos[0]); err != nil {
		if errors.Is(err, client.ErrNotFound) {
			return hintError{fmt.Errorf("link %s: %w", pos[0], client.ErrNotFound), []string{"Run `syncem links` to see your links on this machine"}}
		}
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, map[string]string{"revoked": pos[0]})
		return nil
	}
	printer{a.Stdout}.kv("revoked", pos[0])
	return nil
}

func (a *App) linkOption(ctx context.Context, args []string, jsonOut bool) error {
	pos, err := parse(flag.NewFlagSet("link-option", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	if len(pos) != 3 || pos[2] != "on" && pos[2] != "off" {
		return usageError{"give a user, a granted folder and on or off"}
	}
	name, folder, on := pos[0], pos[1], pos[2] == "on"
	c, err := a.client(ctx)
	if err != nil {
		return err
	}
	nodes, err := c.Nodes(ctx)
	if err != nil {
		return err
	}
	machine := a.Node
	if m, rest, ok := splitNode(folder); ok {
		machine, folder = m, rest
	}
	var node, ctl *client.Node
	for i := range nodes {
		n := &nodes[i]
		if machine == "" && n.Self || machine != "" && (strings.EqualFold(n.Name, machine) || n.ID == machine) {
			node = n
		}
		if n.Control {
			ctl = n
		}
	}
	if node == nil {
		return fmt.Errorf("%w: %s", client.ErrNoNode, machine)
	}
	if ctl == nil {
		return errors.New("no control among the machines you can see; only an admin can change grants")
	}
	cc := c
	if !ctl.Self {
		if cc, _, err = c.ForNode(ctx, ctl.Name); err != nil {
			return err
		}
	}
	users, err := cc.Users(ctx)
	if err != nil {
		return err
	}
	path := client.Clean(folder)
	if path == "" {
		path = "."
	}
	for _, u := range users {
		if !strings.EqualFold(u.Name, name) {
			continue
		}
		found := false
		var have []string
		for i, g := range u.Grants {
			if g.NodeID == node.ID {
				have = append(have, "/"+strings.TrimPrefix(g.Path, "."))
				if g.Path == path {
					u.Grants[i].Links, found = on, true
				}
			}
		}
		if !found {
			return hintError{fmt.Errorf("%s has no grant for %s:/%s: %w", u.Name, node.Name, strings.TrimPrefix(path, "."), client.ErrNotFound),
				[]string{fmt.Sprintf("%s's folders on %s: %s", u.Name, node.Name, strings.Join(have, ", "))}}
		}
		if err := cc.SetGrants(ctx, u.ID, u.Grants); err != nil {
			return err
		}
		state := map[bool]string{true: "on", false: "off"}[on]
		if jsonOut {
			writeJSON(a.Stdout, map[string]string{"user": u.Name, "machine": node.Name, "folder": "/" + strings.TrimPrefix(path, "."), "links": state})
			return nil
		}
		p := printer{a.Stdout}
		p.kv("user", u.Name)
		p.kv("folder", node.Name+":/"+strings.TrimPrefix(path, "."))
		p.kv("public_links", state)
		if !on {
			p.help("Links " + u.Name + " made under this folder no longer open")
		}
		return nil
	}
	return fmt.Errorf("user %s: %w", name, client.ErrNotFound)
}

func linkDownloads(l client.Link) string {
	if l.Limit == 0 {
		return strconv.FormatInt(l.Used, 10) + "/∞"
	}
	return fmt.Sprintf("%d/%d", l.Used, l.Limit)
}

func linkExpiry(l client.Link) string {
	if l.Expires == 0 {
		return "never"
	}
	return stamp(time.Unix(l.Expires, 0))
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
