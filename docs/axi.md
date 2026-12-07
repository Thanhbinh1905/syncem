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
| `error` | Transport or server failure; `error` explains. Safe to retry. | 1 |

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

## Machines

Every op runs on the machine you logged in to, unless the request names another one: a remote path may start with a machine name (`"path":"laptop:/Drop/a.txt"`), or set `"node":"laptop"`. All remote paths of one request must be on the same machine. `nodes` lists the names and the address each one is reached at from here.

## Name conflicts

`push` and `pull` take `if_exists`:

| Value | Effect |
| --- | --- |
| `rename` (default) | Keep both; the new file becomes `name (1).ext`. |
| `overwrite` | Replace the existing file. |
| `skip` | Leave the existing file and list it under `skipped`. |
| `fail` | Refuse with `code: "exists"`. |

`rm` and `mkdir` are idempotent. For a `push` that may be retried after an `error`, use `overwrite` or `skip` so the retry does not create a second copy.
