package cli

import (
	"context"
	"errors"
	"flag"
	"net/http"
	"strings"
)

func (a *App) themes(ctx context.Context, args []string, jsonOut bool) error {
	return a.runManagement(ctx, "theme", args, jsonOut, true, []managementCommand{
		{"list", "", managementGet("api/themes")},
		{"use", "<theme-id>", themeUse},
		{"install", "<owner/repo> [--yes]", themeInstall},
		{"remove", "<theme-id>", managementItem(http.MethodDelete, "api/admin/themes/", nil)},
	})
}

func themeUse(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	if len(args) != 1 || strings.HasPrefix(args[0], "--") {
		return nil, usageError{"give one theme ID"}
	}
	return c.Manage(ctx, http.MethodPut, "api/me/theme", managementResult{"theme": args[0]})
}

func themeInstall(ctx context.Context, c managementTarget, args []string) (managementResult, error) {
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	yes := fs.Bool("yes", false, "")
	pos, err := parse(fs, args)
	if err != nil {
		return nil, err
	}
	if len(pos) != 1 {
		return nil, usageError{"give one public GitHub repository"}
	}
	view, err := c.Manage(ctx, http.MethodPost, "api/admin/themes/inspect", managementResult{"repo": pos[0]})
	if err != nil {
		return nil, err
	}
	if view["up_to_date"] == true {
		delete(view, "preview_image")
		return view, nil
	}
	if view["update"] == true && !*yes {
		return nil, usageError{"theme is installed; pass --yes to approve the update"}
	}
	commit, _ := view["commit"].(string)
	if commit == "" {
		return nil, errors.New("server did not return a theme commit")
	}
	return c.Manage(ctx, http.MethodPost, "api/admin/themes", managementResult{
		"repo": view["repo"], "commit": commit, "ref": view["ref"], "release": view["release"],
	})
}
