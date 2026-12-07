package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/Thanhbinh1905/syncem/internal/client"
	"github.com/Thanhbinh1905/syncem/internal/config"
)

// Text commands: parse flags, run the operation, print it compactly or as --json.

func (a *App) login(ctx context.Context, args []string, jsonOut bool) error {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	user := fs.String("user", a.Config.User, "")
	name := fs.String("name", "", "token name")
	stdin := fs.Bool("password-stdin", false, "")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	server := a.Config.Server
	if len(pos) > 0 {
		server = pos[0]
	}
	if server == "" || len(pos) > 1 {
		return usageError{"give the server URL, e.g. syncem login https://host.tailnet.ts.net --user me"}
	}
	if *user == "" {
		return usageError{"--user is required"}
	}
	var password string
	switch {
	case *stdin:
		line, err := bufio.NewReader(a.Stdin).ReadString('\n')
		if err != nil && line == "" {
			return fmt.Errorf("read password from stdin: %w", err)
		}
		password = strings.TrimRight(line, "\r\n")
	case a.ReadPassword != nil:
		if password, err = a.ReadPassword("password for " + *user + ": "); err != nil {
			return err
		}
	default:
		return usageError{"no terminal to ask for the password: pipe it with --password-stdin"}
	}
	c, err := client.New(server, "", a.HTTP)
	if err != nil {
		return err
	}
	previous, err := config.LoadClient(a.ConfigPath, func(string) string { return "" })
	if err != nil {
		return err
	}
	token, err := c.LoginNamed(ctx, *user, password, *name)
	if err != nil {
		return err
	}
	a.Config = config.Client{Server: c.Server(), Token: token, User: *user}
	if err := config.SaveClient(a.ConfigPath, a.Config); err != nil {
		return fmt.Errorf("save login: %w", err)
	}
	if previous.Token != "" && previous.Token != token {
		old, err := client.New(previous.Server, previous.Token, a.HTTP)
		if err == nil {
			revokeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err = old.RevokeToken(revokeCtx)
			cancel()
		}
		if err != nil {
			fmt.Fprintf(a.Stderr, "warning: could not revoke the previous token: %v\n", err)
		}
	}
	if jsonOut {
		writeJSON(a.Stdout, map[string]string{"server": c.Server(), "user": *user, "config": a.ConfigPath})
		return nil
	}
	p := printer{a.Stdout}
	p.kv("logged_in", *user+" @ "+c.Server())
	p.kv("config", a.ConfigPath)
	p.help("Run `syncem push <file>` to send a file", "Run `syncem ls` to list the shared folder")
	return nil
}

func (a *App) logout(_ context.Context, _ []string, jsonOut bool) error {
	a.Config.Token = ""
	if err := config.SaveClient(a.ConfigPath, a.Config); err != nil {
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, map[string]bool{"logged_out": true})
		return nil
	}
	printer{a.Stdout}.kv("logged_out", a.Config.Server)
	return nil
}

func (a *App) ls(ctx context.Context, args []string, jsonOut bool) error {
	fs := flag.NewFlagSet("ls", flag.ContinueOnError)
	query := fs.String("q", "", "")
	limit := fs.Int("limit", 50, "")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return usageError{"ls takes one folder"}
	}
	folder := first(pos)
	c, err := a.target(ctx, &folder)
	if err != nil {
		return err
	}
	r, err := opLs(ctx, c, folder, *query, *limit)
	if err != nil {
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, r)
		return nil
	}
	p := printer{a.Stdout}
	p.kv("folder", r.Folder)
	if r.Query != "" {
		p.kv("search", r.Query)
	}
	p.kv("count", fmt.Sprintf("%s, %s, %s", plural(r.Folders, "folder", "folders"), plural(r.Files, "file", "files"), humanSize(r.Bytes)))
	rows := make([][]string, 0, len(r.Entries))
	example := ""
	for _, e := range r.Entries {
		name, size := e.Name, humanSize(e.Size)
		if e.Type == "folder" {
			name += "/"
			size = plural(int(e.Size), "item", "items")
		} else if example == "" {
			example = quoteArg(path.Join(strings.TrimPrefix(r.Folder, "/"), e.Name))
		}
		rows = append(rows, []string{name, size, stamp(e.Modified)})
	}
	label := "entries"
	switch {
	case r.Total == 0 && r.Query != "":
		label = "entries (no name matches)"
	case r.Total == 0:
		label = "entries (folder is empty)"
	}
	p.table(label, []string{"name", "size", "modified"}, rows)
	var hints []string
	if r.Truncated {
		hints = append(hints, fmt.Sprintf("Showing %d of %d; add --limit 0 for all", len(r.Entries), r.Total))
	}
	if example != "" {
		hints = append(hints, "Run `syncem pull "+example+"` to download")
	}
	if r.Total == 0 && r.Query == "" {
		hints = append(hints, "Run `syncem push <file> --to "+r.Folder+"` to upload here")
	}
	p.help(hints...)
	return nil
}

func (a *App) push(ctx context.Context, args []string, jsonOut bool) error {
	fs := flag.NewFlagSet("push", flag.ContinueOnError)
	to := fs.String("to", "", "")
	name := fs.String("name", "", "")
	ifExists := fs.String("if-exists", "", "")
	overwrite := fs.Bool("overwrite", false, "")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return usageError{"give files, folders or - for stdin"}
	}
	if *overwrite {
		*ifExists = IfExistsOverwrite
	}
	policy, err := checkPolicy(*ifExists)
	if err != nil {
		return err
	}
	if *name != "" && len(pos) > 1 {
		return usageError{"--name works with a single file"}
	}
	c, err := a.target(ctx, to)
	if err != nil {
		return err
	}
	var srcs []source
	var locals []string
	for _, p := range pos {
		if p != "-" {
			locals = append(locals, p)
			continue
		}
		b, err := io.ReadAll(a.Stdin)
		if err != nil {
			return fmt.Errorf("read stdin: %w", err)
		}
		n := *name
		if n == "" {
			n = "stdin-" + time.Now().Format("2006-01-02-150405") + ".txt"
		}
		srcs = append(srcs, bytesSource(path.Join(client.Clean(*to), n), b))
	}
	more, err := localSources(locals, *to, *name)
	if err != nil {
		return err
	}
	srcs = append(srcs, more...)
	r, err := opPush(ctx, c, srcs, policy)
	if err != nil {
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, r)
		return nil
	}
	p := printer{a.Stdout}
	rows := make([][]string, 0, len(r.Uploaded))
	for _, u := range r.Uploaded {
		note := ""
		if u.RenamedFrom != "" {
			note = "renamed: " + u.RenamedFrom + " existed"
		}
		rows = append(rows, []string{u.Path, humanSize(u.Size), note})
	}
	p.table("uploaded", []string{"path", "size", "note"}, rows)
	if len(r.Skipped) > 0 {
		p.list("skipped_existing", r.Skipped)
	}
	p.kv("total", plural(len(r.Uploaded), "file", "files")+", "+humanSize(r.Bytes))
	p.kv("open", r.Folder)
	return nil
}

func (a *App) pull(ctx context.Context, args []string, jsonOut bool) error {
	fs := flag.NewFlagSet("pull", flag.ContinueOnError)
	out := fs.String("o", ".", "")
	ifExists := fs.String("if-exists", "", "")
	overwrite := fs.Bool("overwrite", false, "")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 0 {
		return usageError{"give at least one remote path"}
	}
	if *overwrite {
		*ifExists = IfExistsOverwrite
	}
	policy, err := checkPolicy(*ifExists)
	if err != nil {
		return err
	}
	c, err := a.target(ctx, ptrs(pos)...)
	if err != nil {
		return err
	}
	if *out == "-" {
		if len(pos) != 1 {
			return usageError{"-o - streams exactly one file"}
		}
		body, _, err := c.Get(ctx, client.Clean(pos[0]))
		if err != nil {
			return fmt.Errorf("%s: %w", client.Clean(pos[0]), err)
		}
		defer body.Close()
		_, err = io.Copy(a.Stdout, body)
		return err
	}
	r, err := opPull(ctx, c, pos, *out, policy)
	if err != nil {
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, r)
		return nil
	}
	p := printer{a.Stdout}
	rows := make([][]string, 0, len(r.Downloaded))
	for _, d := range r.Downloaded {
		rows = append(rows, []string{d.Local, humanSize(d.Size)})
	}
	p.table("downloaded", []string{"local", "size"}, rows)
	if len(r.Skipped) > 0 {
		p.list("skipped_existing", r.Skipped)
	}
	p.kv("total", plural(len(r.Downloaded), "file", "files")+", "+humanSize(r.Bytes))
	return nil
}

func (a *App) rm(ctx context.Context, args []string, jsonOut bool) error {
	pos, err := parse(flag.NewFlagSet("rm", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	c, err := a.target(ctx, ptrs(pos)...)
	if err != nil {
		return err
	}
	r, err := opRm(ctx, c, pos)
	if err != nil {
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, r)
		return nil
	}
	p := printer{a.Stdout}
	p.list("deleted", r.Deleted)
	if len(r.Absent) > 0 {
		p.list("already_absent", r.Absent)
	}
	return nil
}

func (a *App) mkdir(ctx context.Context, args []string, jsonOut bool) error {
	pos, err := parse(flag.NewFlagSet("mkdir", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageError{"give one folder path"}
	}
	c, err := a.target(ctx, &pos[0])
	if err != nil {
		return err
	}
	r, err := opMkdir(ctx, c, pos[0])
	if err != nil {
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, r)
		return nil
	}
	p := printer{a.Stdout}
	p.kv(r.State, r.Folder+"/")
	p.help("Run `syncem push <file> --to " + quoteArg(r.Folder) + "` to upload into it")
	return nil
}

func (a *App) mv(ctx context.Context, args []string, jsonOut bool) error {
	fs := flag.NewFlagSet("mv", flag.ContinueOnError)
	overwrite := fs.Bool("overwrite", false, "")
	pos, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 2 {
		return usageError{"give <from> and <to>"}
	}
	c, err := a.target(ctx, &pos[0], &pos[1])
	if err != nil {
		return err
	}
	r, err := opMv(ctx, c, pos[0], pos[1], *overwrite)
	if err != nil {
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, r)
		return nil
	}
	printer{a.Stdout}.kv("moved", r.From+" -> "+r.To)
	return nil
}

func (a *App) url(ctx context.Context, args []string, jsonOut bool) error {
	pos, err := parse(flag.NewFlagSet("url", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return usageError{"give one path"}
	}
	target := first(pos)
	c, err := a.target(ctx, &target)
	if err != nil {
		return err
	}
	r, err := opURL(ctx, c, target)
	if err != nil {
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, r)
		return nil
	}
	fmt.Fprintln(a.Stdout, r.URL)
	return nil
}

func first(s []string) string {
	if len(s) == 0 {
		return ""
	}
	return s[0]
}

func quoteArg(s string) string {
	if strings.ContainsAny(s, " '\"$`\\()&;|<>*?") {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return s
}

func (a *App) nodes(ctx context.Context, args []string, jsonOut bool) error {
	if _, err := parse(flag.NewFlagSet("nodes", flag.ContinueOnError), args); err != nil {
		return err
	}
	c, err := a.client()
	if err != nil {
		return err
	}
	r, err := opNodes(ctx, c)
	if err != nil {
		return err
	}
	if jsonOut {
		writeJSON(a.Stdout, r)
		return nil
	}
	p := printer{a.Stdout}
	rows := [][]string{}
	example := ""
	for _, n := range r.Nodes {
		role := ""
		switch {
		case n.Self && n.Control:
			role = "this, control"
		case n.Self:
			role = "this"
		case n.Control:
			role = "control"
		}
		reach := "no reachable address"
		if n.Online != nil && !*n.Online {
			reach = "offline"
		}
		if n.Best != "" {
			reach = fmt.Sprintf("%s (%s, %d ms)", n.Best, n.BestKind, n.Ms)
		}
		if example == "" && !n.Self {
			example = n.Name
		}
		rows = append(rows, []string{n.Name, n.ID, role, reach})
	}
	p.table("machines", []string{"name", "id", "role", "reachable_at"}, rows)
	if example != "" {
		p.help("Prefix a remote path with a machine name to use it, e.g. `syncem ls " + quoteArg(example+":/") + "`")
	}
	return nil
}

func ptrs(s []string) []*string {
	out := make([]*string, len(s))
	for i := range s {
		out[i] = &s[i]
	}
	return out
}
