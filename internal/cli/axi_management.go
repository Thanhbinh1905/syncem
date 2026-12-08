package cli

import (
	"context"
	"net/http"
)

func (a *App) axiManagement(ctx context.Context, req axiRequest) (managementResult, error) {
	a.Node = req.Node
	c, err := a.managementTarget(ctx, req.Op != "access_show" && req.Op != "access_check")
	if err != nil {
		return nil, err
	}
	switch req.Op {
	case "token_list":
		return tokenList(ctx, c, nil)
	case "token_create":
		return createManagementToken(ctx, c, req.Name, req.Expires, false, req.Scopes, false)
	case "token_revoke":
		return tokenRevoke(ctx, c, []string{req.ID})
	case "admin_user_list":
		return c.Manage(ctx, http.MethodGet, "api/admin/users", nil)
	case "admin_node_list":
		return c.Manage(ctx, http.MethodGet, "api/admin/nodes", nil)
	case "join_code_create":
		return createJoinCode(ctx, c, req.URLs)
	case "access_show":
		return c.Manage(ctx, http.MethodGet, accessEndpoint, nil)
	case "access_check":
		return accessCheck(ctx, c, nil)
	default:
		return nil, usageError{"unknown management operation"}
	}
}
