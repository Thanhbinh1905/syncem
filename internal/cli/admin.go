package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Thanhbinh1905/syncem/internal/client"
)

func (a *App) admin(ctx context.Context, args []string, jsonOut bool) error {
	return a.runManagement(ctx, "admin", args, jsonOut, true, []managementCommand{
		{"user list", "", managementGet("api/admin/users")},
		{"user promote", "<user>", adminUser(http.MethodPatch, managementResult{"role": "admin"})},
		{"user demote", "<user>", adminUser(http.MethodPatch, managementResult{"role": "member"})},
		{"user lock", "<user>", adminUser(http.MethodPatch, managementResult{"locked": true})},
		{"user unlock", "<user>", adminUser(http.MethodPatch, managementResult{"locked": false})},
		{"user delete", "<user>", adminUser(http.MethodDelete, nil)},
		{"user grants set", "<user> --grants-file FILE|-", a.adminGrants},
		{"invite create", "<name> [--role admin|member] [--grants-file FILE|-] | --reset USER", a.adminInvite},
		{"invite list", "", managementGet("api/admin/invites")},
		{"invite cancel", "<invite-id>", managementItem(http.MethodDelete, "api/admin/invites/", nil)},
		{"session list", "", managementGet("api/admin/sessions")},
		{"session end", "<session-id>", managementItem(http.MethodDelete, "api/admin/sessions/", nil)},
		{"join-code create", "[--url CONTROL_URL ...]", adminJoinCode},
		{"node list", "", managementGet("api/admin/nodes")},
		{"node remove", "<node>", adminRemoveNode},
		{"node relay-name", "<node> <hostname>", adminRelayName},
	})
}

func adminUser(method string, body any) managementAction {
	return func(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
		if len(args) != 1 || strings.HasPrefix(args[0], "--") {
			return nil, usageError{"give one user name or ID"}
		}
		id, err := userID(ctx, c.Client, args[0])
		if err != nil {
			return nil, err
		}
		return c.Manage(ctx, method, "api/admin/users/"+url.PathEscape(id), body)
	}
}

func userID(ctx context.Context, c *client.Client, user string) (string, error) {
	users, err := c.Users(ctx)
	if err != nil {
		return "", err
	}
	var named string
	for _, u := range users {
		if u.ID == user {
			return u.ID, nil
		}
		if strings.EqualFold(u.Name, user) {
			named = u.ID
		}
	}
	if named != "" {
		return named, nil
	}
	return "", fmt.Errorf("%w: user %q", client.ErrNotFound, user)
}

func (a *App) adminGrants(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	fs := flag.NewFlagSet("grants set", flag.ContinueOnError)
	file := fs.String("grants-file", "", "")
	pos, err := parse(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 || *file == "" {
		return nil, usageError{"give a user name or ID and --grants-file"}
	}
	grants, err := a.readGrants(*file)
	if err != nil {
		return nil, err
	}
	id, err := userID(ctx, c.Client, pos[0])
	if err != nil {
		return nil, err
	}
	if err := c.SetGrants(ctx, id, grants); err != nil {
		return nil, err
	}
	return managementResult{"ok": true}, nil
}

func (a *App) readGrants(file string) ([]client.Grant, error) {
	r := a.Stdin
	if file != "-" {
		f, err := os.Open(file)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r = f
	}
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var grants []client.Grant
	if err := dec.Decode(&grants); err != nil {
		return nil, usageError{"invalid grants: " + err.Error()}
	}
	if grants == nil || !errors.Is(dec.Decode(new(any)), io.EOF) {
		return nil, usageError{"grants must be a single JSON array; use [] to clear all grants"}
	}
	return grants, nil
}

func (a *App) adminInvite(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	fs := flag.NewFlagSet("invite create", flag.ContinueOnError)
	role := fs.String("role", "", "")
	reset := fs.String("reset", "", "")
	file := fs.String("grants-file", "", "")
	pos, err := parse(fs, args)
	if err != nil {
		return nil, err
	}
	body := managementResult{}
	if *reset != "" {
		if len(pos) != 0 || *file != "" || *role != "" {
			return nil, usageError{"--reset cannot be combined with a name, --role or --grants-file"}
		}
		id, err := userID(ctx, c.Client, *reset)
		if err != nil {
			return nil, err
		}
		body["user_id"] = id
	} else {
		if len(pos) != 1 || (*role != "" && *role != "admin" && *role != "member") {
			return nil, usageError{"give a name and, optionally, --role admin or --role member"}
		}
		body["name"], body["role"] = pos[0], *role
		if *file != "" {
			grants, err := a.readGrants(*file)
			if err != nil {
				return nil, err
			}
			body["grants"] = grants
		}
	}
	out, err := c.Manage(ctx, http.MethodPost, "api/admin/invites", body)
	if err != nil {
		return nil, err
	}
	token, ok := out["token"].(string)
	if !ok || token == "" {
		return nil, errors.New("server did not return an invite token")
	}
	out["url"] = c.shareOrigin() + "/invite/" + url.PathEscape(token)
	delete(out, "token")
	return out, nil
}

func adminRemoveNode(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	if len(args) != 1 || strings.HasPrefix(args[0], "--") {
		return nil, usageError{"give one node name or ID"}
	}
	id, err := nodeID(ctx, c.Client, args[0])
	if err != nil {
		return nil, err
	}
	return c.Manage(ctx, http.MethodDelete, "api/admin/nodes/"+url.PathEscape(id), nil)
}

func adminRelayName(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	if len(args) != 2 || strings.HasPrefix(args[0], "--") || strings.HasPrefix(args[1], "--") {
		return nil, usageError{"give a node name or ID and a relay hostname"}
	}
	id, err := nodeID(ctx, c.Client, args[0])
	if err != nil {
		return nil, err
	}
	return c.Manage(ctx, http.MethodPut, "api/admin/nodes/"+url.PathEscape(id)+"/relay-name", managementResult{"relay_name": args[1]})
}

func nodeID(ctx context.Context, c *client.Client, name string) (string, error) {
	nodes, err := c.Nodes(ctx)
	if err != nil {
		return "", err
	}
	n, ok := client.FindNode(nodes, name)
	if !ok {
		return "", fmt.Errorf("%w: node %q", client.ErrNotFound, name)
	}
	return n.ID, nil
}
