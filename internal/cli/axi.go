package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"

	"github.com/Thanhbinh1905/syncem/internal/client"
)

// `syncem axi` reads one JSON request on stdin and writes one JSON envelope on
// stdout. The envelope always carries version, op and outcome:
//   - ok: the operation succeeded; its result fields sit next to outcome.
//   - refused: the request was understood and declined (bad field, not found,
//     name taken, not logged in); error and code say why. Exit code 0.
//   - error: transport or server failure. Exit code 1.

const (
	axiVersion   = 1
	axiLsDefault = 200
)

type axiRequest struct {
	Version   int            `json:"version"`
	Op        string         `json:"op"`
	Path      string         `json:"path"`
	Paths     []string       `json:"paths"`
	Q         string         `json:"q"`
	Limit     *int           `json:"limit"`
	Files     []string       `json:"files"`
	To        string         `json:"to"`
	Text      *string        `json:"text"`
	Base64    []byte         `json:"base64"`
	IfExists  string         `json:"if_exists"`
	From      string         `json:"from"`
	Overwrite bool           `json:"overwrite"`
	Inline    bool           `json:"inline"`
	Node      string         `json:"node"`
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Scopes    []client.Scope `json:"scopes"`
	Expires   string         `json:"expires"`
	URLs      []string       `json:"urls"`
}

type axiOp struct {
	Op      string   `json:"op"`
	Mutates bool     `json:"mutates"`
	Fields  []string `json:"fields"`
	Does    string   `json:"does"`
}

var axiOps = []axiOp{
	{"ops", false, []string{}, "list operations and the protocol range"},
	{"status", false, []string{}, "server, user and whether the saved login works"},
	{"ls", false, []string{"path", "q", "limit"}, "list a folder newest first (limit defaults to 200, 0 for all), or search names below it with q"},
	{"push", true, []string{"files", "to", "path", "text", "base64", "if_exists"}, "upload local files/folders into folder `to`, or inline text/base64 content to file `path`; if_exists: rename (default), overwrite, skip, fail"},
	{"pull", false, []string{"path", "paths", "to", "inline", "if_exists"}, "download into local folder `to`, or with inline:true return one file as text (UTF-8) or base64, up to 8 MB"},
	{"rm", true, []string{"path", "paths"}, "delete files or folders; missing paths are reported as absent, not refused"},
	{"mkdir", true, []string{"path"}, "create a folder and its parents; an existing folder is ok"},
	{"mv", true, []string{"from", "to", "overwrite"}, "rename or move; a `to` ending in / moves into that folder"},
	{"url", false, []string{"path"}, "browser link for a path"},
	{"nodes", false, []string{}, "machines you can reach, with the fastest address of each"},
	{"token_list", false, []string{}, "list your API and WebDAV token sessions without their secrets"},
	{"token_create", true, []string{"name", "scopes", "expires"}, "issue a scoped token; scopes must not be empty; expires: 7d, 30d, 90d (default), 1y or never"},
	{"token_revoke", true, []string{"id"}, "end one of your token sessions by ID"},
	{"admin_user_list", false, []string{}, "list users and their grants on the control"},
	{"admin_node_list", false, []string{}, "list devices with admin details on the control"},
	{"join_code_create", true, []string{"urls"}, "create a one-use join code, join link and install command; urls overrides the control addresses"},
	{"access_show", false, []string{"node"}, "show device access settings and status without the relay secret"},
	{"access_check", false, []string{"node"}, "probe its advertised addresses from the target machine"},
}

func (a *App) axi(ctx context.Context, stdin io.Reader) int {
	var req axiRequest
	dec := json.NewDecoder(stdin)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return a.envelope(req, nil, usageError{"bad request JSON: " + err.Error()})
	}
	if req.Version != axiVersion {
		return a.envelope(req, nil, usageError{fmt.Sprintf("unsupported version %d; this CLI speaks version %d", req.Version, axiVersion)})
	}
	result, err := a.axiRun(ctx, req)
	return a.envelope(req, result, err)
}

func (a *App) axiRun(ctx context.Context, req axiRequest) (any, error) {
	switch req.Op {
	case "ops":
		return map[string]any{"protocol": map[string]int{"min": axiVersion, "max": axiVersion}, "ops": axiOps}, nil
	case "status":
		return a.status(ctx), nil
	case "token_list", "token_create", "token_revoke", "admin_user_list", "admin_node_list", "join_code_create", "access_show", "access_check":
		out, err := a.axiManagement(ctx, req)
		var status *client.StatusError
		if errors.As(err, &status) && status.Code == http.StatusBadRequest {
			return nil, usageError{status.Error()}
		}
		return out, err
	}
	known := false
	for _, o := range axiOps {
		known = known || o.Op == req.Op
	}
	if !known {
		return nil, usageError{fmt.Sprintf("unknown op %q; send {\"version\":1,\"op\":\"ops\"} to list them", req.Op)}
	}
	if req.Op == "nodes" {
		c, err := a.client(ctx)
		if err != nil {
			return nil, err
		}
		return opNodes(ctx, c)
	}
	// Every remote path field may start with "machine:"; `node` names the machine too.
	a.Node = req.Node
	remote := []*string{&req.Path, &req.From}
	for i := range req.Paths {
		remote = append(remote, &req.Paths[i])
	}
	if req.Op == "push" || req.Op == "mv" {
		remote = append(remote, &req.To) // for pull, `to` is a local folder
	}
	var nonEmpty []*string
	for _, p := range remote {
		if *p != "" {
			nonEmpty = append(nonEmpty, p)
		}
	}
	c, err := a.target(ctx, nonEmpty...)
	if err != nil {
		return nil, err
	}
	policy, err := checkPolicy(req.IfExists)
	if err != nil {
		return nil, err
	}
	paths := req.Paths
	if req.Path != "" {
		paths = append([]string{req.Path}, paths...)
	}

	switch req.Op {
	case "ls":
		limit := axiLsDefault
		if req.Limit != nil {
			limit = *req.Limit
		}
		return opLs(ctx, c, req.Path, req.Q, limit)
	case "push":
		var srcs []source
		switch {
		case req.Text != nil && req.Base64 != nil:
			return nil, usageError{"give text or base64, not both"}
		case req.Text != nil || req.Base64 != nil:
			if req.Path == "" || len(req.Files) > 0 {
				return nil, usageError{"inline content needs `path` (the remote file) and no `files`"}
			}
			b := req.Base64
			if req.Text != nil {
				b = []byte(*req.Text)
			}
			srcs = []source{bytesSource(path.Join(client.Clean(req.To), req.Path), b)}
		default:
			if len(req.Files) == 0 {
				return nil, usageError{"give `files` (local paths) or `path` with `text`/`base64`"}
			}
			if srcs, err = localSources(req.Files, req.To, ""); err != nil {
				return nil, err
			}
		}
		return opPush(ctx, c, srcs, policy)
	case "pull":
		if req.Inline {
			if len(paths) != 1 {
				return nil, usageError{"inline pull reads exactly one file `path`"}
			}
			return opRead(ctx, c, paths[0])
		}
		if len(paths) == 0 || req.To == "" {
			return nil, usageError{"give `path` or `paths`, and `to` (a local folder), or set inline:true"}
		}
		return opPull(ctx, c, paths, req.To, policy)
	case "rm":
		return opRm(ctx, c, paths)
	case "mkdir":
		return opMkdir(ctx, c, req.Path)
	case "mv":
		if req.From == "" || req.To == "" {
			return nil, usageError{"give `from` and `to`"}
		}
		return opMv(ctx, c, req.From, req.To, req.Overwrite)
	case "url":
		return opURL(ctx, c, req.Path)
	}
	return nil, nil
}

func (a *App) envelope(req axiRequest, result any, err error) int {
	env := map[string]any{}
	if err == nil && result != nil {
		if fields, ok := result.(map[string]any); ok {
			env = fields
		} else {
			b, _ := json.Marshal(result)
			_ = json.Unmarshal(b, &env)
		}
	}
	env["version"] = axiVersion
	env["op"] = req.Op
	code := ExitOK
	if err == nil {
		env["outcome"] = "ok"
	} else if reason := refusal(err); reason != "" {
		env["outcome"] = "refused"
		env["code"] = reason
		env["error"] = err.Error()
	} else {
		env["outcome"] = "error"
		env["error"] = err.Error()
		code = ExitError
	}
	writeJSON(a.Stdout, env)
	return code
}

// refusal names a declined request, or returns "" for a real failure.
func refusal(err error) string {
	var ue usageError
	switch {
	case errors.As(err, &ue):
		return "bad_request"
	case errors.Is(err, client.ErrUnauthorized), errors.Is(err, errNotLoggedIn):
		return "not_logged_in"
	case errors.Is(err, client.ErrNotFound):
		return "not_found"
	case errors.Is(err, client.ErrExists):
		return "exists"
	case errors.Is(err, client.ErrForbidden):
		return "forbidden"
	case errors.Is(err, client.ErrQuota):
		return "quota"
	}
	return ""
}
