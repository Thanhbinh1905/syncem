package cli

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"strings"

	"github.com/Thanhbinh1905/syncem/internal/client"
)

func (a *App) tokens(ctx context.Context, args []string, jsonOut bool) error {
	return a.runManagement(ctx, "token", args, jsonOut, true, []managementCommand{
		{"create", "[--name NAME] (--scope NODE:/FOLDER=read|write ... | --full-account) [--expires 7d|30d|90d|1y|never] [--webdav]", tokenCreate},
		{"list", "", tokenList},
		{"revoke", "<session-id>", tokenRevoke},
	})
}

func tokenCreate(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	fs := flag.NewFlagSet("create", flag.ContinueOnError)
	name := fs.String("name", "", "")
	full := fs.Bool("full-account", false, "")
	expires := fs.String("expires", "90d", "")
	webdav := fs.Bool("webdav", false, "")
	var specs []string
	fs.Func("scope", "", func(s string) error { specs = append(specs, s); return nil })
	pos, err := parse(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 0 || *full == (len(specs) != 0) {
		return nil, usageError{"choose --scope (repeatable) or --full-account"}
	}
	var scopes []client.Scope
	if len(specs) != 0 {
		nodes, err := c.Nodes(ctx)
		if err != nil {
			return nil, err
		}
		scopes = make([]client.Scope, 0, len(specs))
		for _, spec := range specs {
			machine, folder, found := splitNode(spec)
			i := strings.LastIndexByte(folder, '=')
			if !found || i <= 0 || !strings.HasPrefix(folder, "/") || (folder[i+1:] != "read" && folder[i+1:] != "write") {
				return nil, usageError{"scope must be NODE:/FOLDER=read or NODE:/FOLDER=write"}
			}
			n, ok := client.FindNode(nodes, machine)
			if !ok {
				return nil, usageError{"unknown scope node " + machine}
			}
			scopes = append(scopes, client.Scope{NodeID: n.ID, Path: folder[:i], Access: folder[i+1:]})
		}
	}
	return createManagementToken(ctx, c, *name, *expires, *webdav, scopes, *full)
}

func createManagementToken(ctx context.Context, c managementTarget, name, expires string, webdav bool, scopes []client.Scope, full bool) (managementResult, error) {
	if full == (len(scopes) != 0) || (full && scopes != nil) {
		return nil, usageError{"choose one or more scopes or explicit full-account access"}
	}
	if expires == "" {
		expires = "90d"
	}
	days := map[string]int{"7d": 7, "30d": 30, "90d": 90, "1y": 365, "never": 0}
	d, ok := days[expires]
	if !ok {
		return nil, usageError{"expiry must be 7d, 30d, 90d, 1y or never"}
	}
	kind := "agent"
	if webdav {
		kind = "mount"
	}
	body := managementResult{"name": name, "kind": kind, "expires_in": d * 86400}
	if len(scopes) > 0 {
		for _, s := range scopes {
			if s.NodeID == "" || !strings.HasPrefix(s.Path, "/") || (s.Access != "read" && s.Access != "write") {
				return nil, usageError{"every scope needs node_id, an absolute folder path and read or write access"}
			}
		}
		body["scopes"] = scopes
	}
	mountURL := c.Server()
	if webdav && len(scopes) > 0 && scopes[0].NodeID != c.control.ID {
		mount, _, err := c.ForNode(ctx, scopes[0].NodeID)
		if err != nil {
			return nil, err
		}
		mountURL = mount.Server()
	}
	if d > 0 {
		me, err := c.Manage(ctx, http.MethodGet, "api/me", nil)
		if err != nil {
			return nil, err
		}
		if me["token_expiry"] != true {
			return nil, errors.New("the control does not support token expiry; update the control or explicitly choose never")
		}
	}
	result, err := c.Manage(ctx, http.MethodPost, "api/me/tokens", body)
	if err != nil {
		return nil, err
	}
	result["server"] = c.shareOrigin()
	if _, ok := result["expires"]; !ok && d == 0 {
		result["expires"] = 0
	}
	if webdav {
		result["url"] = mountURL + "/dav/"
	}
	return result, nil
}

func tokenList(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	out, err := managementGet("api/me/sessions")(ctx, c, args)
	if err != nil {
		return nil, err
	}
	tokens := []any{}
	sessions, _ := out["sessions"].([]any)
	for _, item := range sessions {
		if s, ok := item.(map[string]any); ok && s["kind"] == "api" {
			tokens = append(tokens, s)
		}
	}
	return managementResult{"tokens": tokens, "current": out["current"]}, nil
}

func tokenRevoke(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	if len(args) != 1 || args[0] == "" {
		return nil, usageError{"give one token session ID"}
	}
	out, err := tokenList(ctx, c, nil)
	if err != nil {
		return nil, err
	}
	for _, item := range out["tokens"].([]any) {
		if item.(map[string]any)["id"] == args[0] {
			return managementItem(http.MethodDelete, "api/me/sessions/", nil)(ctx, c, args)
		}
	}
	return nil, client.ErrNotFound
}
