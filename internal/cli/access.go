package cli

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"strconv"
	"strings"
)

const accessEndpoint = "api/node/access"

func (a *App) access(ctx context.Context, args []string, jsonOut bool) error {
	return a.runManagement(ctx, "access", args, jsonOut, false, []managementCommand{
		{"show", "", managementGet(accessEndpoint)},
		{"set", "[--name NAME] [--domain DOMAIN] [--tls-port PORT] [--address URL ... | --clear-addresses]", accessSet},
		{"relay pair", "<hostname> [--code-stdin]", a.accessRelayPair},
		{"relay disconnect", "", accessRelayDisconnect},
		{"check", "", accessCheck},
	})
}

func accessSet(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	name := fs.String("name", "", "")
	domain := fs.String("domain", "", "")
	port := fs.Int("tls-port", 0, "")
	clear := fs.Bool("clear-addresses", false, "")
	addresses := []string{}
	fs.Func("address", "", func(s string) error {
		if s == "" {
			return errors.New("empty URL, use --clear-addresses to remove all")
		}
		addresses = append(addresses, s)
		return nil
	})
	pos, err := parse(fs, args)
	if err != nil {
		return nil, err
	}
	if fs.NFlag() == 0 || len(pos) != 0 || *port < 0 || *port > 65535 || (*clear && len(addresses) != 0) {
		return nil, usageError{"specify settings to change; TLS port is 1-65535 (0 to clear)"}
	}
	body := managementResult{}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "name":
			body["name"] = *name
		case "domain":
			body["domain"] = *domain
		case "tls-port":
			addr := ""
			if *port != 0 {
				addr = ":" + strconv.Itoa(*port)
			}
			body["tls_addr"] = addr
		}
	})
	if *clear || len(addresses) > 0 {
		body["extra"] = addresses
	}
	if len(body) == 0 {
		return nil, usageError{"specify settings to change"}
	}
	return patchAccess(ctx, c, body)
}

func patchAccess(ctx context.Context, c managementTarget, body managementResult) (managementResult, error) {
	out, err := c.Manage(ctx, http.MethodGet, accessEndpoint, nil)
	if err != nil {
		return nil, err
	}
	rev, ok := out["revision"].(string)
	if !ok || rev == "" {
		return nil, errors.New("server did not return an Access revision")
	}
	body["revision"] = rev
	return c.Manage(ctx, http.MethodPatch, accessEndpoint, body)
}

func (a *App) accessRelayPair(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	fs := flag.NewFlagSet("relay pair", flag.ContinueOnError)
	stdin := fs.Bool("code-stdin", false, "")
	pos, err := parse(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 || pos[0] == "" {
		return nil, usageError{"give one hostname; enter the pairing code at the prompt or on stdin"}
	}
	secrets, err := a.readSecrets(*stdin, "--code-stdin", "Relay pairing code: ")
	if err != nil {
		return nil, err
	}
	code := strings.TrimSpace(secrets[0])
	if code == "" {
		return nil, usageError{"empty pairing code"}
	}
	return patchAccess(ctx, c, managementResult{"relay_host": pos[0], "relay_code": code})
}

func accessRelayDisconnect(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	if len(args) != 0 {
		return nil, usageError{"unexpected arguments"}
	}
	return patchAccess(ctx, c, managementResult{"relay_host": "", "relay_code": ""})
}

func accessCheck(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	if len(args) != 0 {
		return nil, usageError{"unexpected arguments"}
	}
	return c.Manage(ctx, http.MethodPost, "api/node/check", nil)
}
