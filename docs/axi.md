# JSON interface

`syncem axi` reads one JSON request on stdin and writes one JSON envelope on stdout. It uses the login saved by `syncem login` (or `SYNCEM_SERVER` and `SYNCEM_TOKEN`).

```sh
printf '%s\n' '{"version":1,"op":"ls","path":"inbox"}' | syncem axi
```

## Envelope

Every answer carries `version`, `op` and `outcome`. The operation's result fields sit beside them.

| `outcome` | Meaning | Exit code |
| --- | --- | --- |
| `ok` | The operation succeeded. | 0 |
| `refused` | The request was understood and declined. `code` is `bad_request`, `not_found`, `exists`, `forbidden` (no permission), `quota` (size limit reached) or `not_logged_in`; `error` explains. | 0 |
| `error` | Transport or server failure; `error` explains. A mutating operation may already have succeeded. | 1 |

A refused request still exits 0, so scripts check `outcome`. Unknown request fields are refused, which catches typos.

## Operations

`{"version":1,"op":"ops"}` returns this table from the binary itself.

| Op | Fields | Result |
| --- | --- | --- |
| `status` | | `server`, `user`, `logged_in`, root folder and file counts |
| `ls` | `path`, `q`, `limit` (default 200, 0 for all) | `entries` newest first with `name`, `type`, `size`, `modified`, `url`; `total`, `truncated` |
| `push` | `files` (local paths) and `to`, or `path` with `text` or `base64` | `uploaded` with `path`, `size`, `url`, `renamed_from`; `skipped`; `folder_url` |
| `pull` | `path` or `paths`, `to` (local folder) | `downloaded` with `remote`, `local`, `size`; `skipped` |
| `pull` | `path`, `inline: true` | `text` for UTF-8, otherwise `base64`; up to 8 MB |
| `rm` | `path` or `paths` | `deleted`, `absent` |
| `mkdir` | `path` | `state`: `created` or `exists` |
| `mv` | `from`, `to` (ending in `/` moves into it), `overwrite` | `from`, `to`, `url` |
| `url` | `path` | `url`, `type` |
| `nodes` | | `nodes` with `id`, `name`, `self`, `control`, `online` (from the control only), `addrs`, `reachable_at`, `reachable_kind` |
| `token_list` | | `tokens` with session IDs, `current`; no token secrets |
| `token_create` | `name`, `scopes`, `expires` (default `90d`) | `token`, `session`, `user`, `server`, `expires` (Unix seconds; `0` for never) |
| `token_revoke` | `id` (session ID) | `ok` |
| `admin_user_list` | | `users` with roles, lock state, and grants |
| `admin_node_list` | | `nodes` with relay assignments and Access warnings |
| `join_code_create` | `urls` (optional list of control origins) | `code`, `url` (join link), `install_command`, `expires` (Unix seconds) |
| `access_show` | `node` (optional) | `settings`, `revision`, `status`, `addrs`, and Tailscale details; no relay secret |
| `access_check` | `node` (optional) | `results` of probes from the node |

`token_create` requires a nonempty `scopes` array. Each entry has `node_id`, `path` (`/` for the root), and `access` (`read` or `write`). The expiry choices are `7d`, `30d`, `90d`, `1y`, and `never`. Use the CLI for explicit full-account or WebDAV token creation.

The control runs the token, admin, and join-code operations. They require an unscoped login. `admin_user_list`, `admin_node_list`, `join_code_create`, and both Access operations also require an admin. Do not log `token_create` or `join_code_create` output. A retry after a connection failure can create another token or code.

## Machines

File and Access operations run on the machine you logged in to unless you specify `"node":"laptop"`. File operations also accept a machine prefix (`"path":"laptop:/Drop/a.txt"`). All remote paths in one request must name the same machine. `nodes` lists each node's name and an address you can reach.

## Name conflicts

`push` and `pull` take `if_exists`:

| Value | Effect |
| --- | --- |
| `rename` (default) | Keep both; the new file becomes `name (1).ext`. |
| `overwrite` | Replace the existing file. |
| `skip` | Leave the existing file and list it under `skipped`. |
| `fail` | Refuse with `code: "exists"`. |

`rm` and `mkdir` are idempotent. For a `push` that may be retried after an `error`, use `overwrite` or `skip` so the retry does not create a second copy.
