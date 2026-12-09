# CLAUDE.md

syncem is one Go binary for sharing folders through a web UI, WebDAV, and a CLI, with an optional TLS passthrough relay. Before changing behavior or permissions, read the relevant section of [docs/design.md](docs/design.md) and update it in the same change.

## Commands

Run the checks in [CI](.github/workflows/ci.yml) before publishing:

```sh
go vet ./...
go test -race ./...
node --test web/*.test.cjs
golangci-lint run
shellcheck scripts/install.sh scripts/install_test.sh
sh scripts/install_test.sh
```

- CI uses `golangci-lint` v2.15.0 with import rules in `.golangci.yml`.
- To run a single test, use `go test -race ./internal/links -run '^TestFileLinkPage$' -count=1`. To exercise a cluster over HTTP, run `go test -race ./internal/app -run '^TestCluster$'`.
- Browser tests start Chrome with `testbrowser.New` from `internal/testbrowser`. Outside CI they skip if `google-chrome` is missing.
- Start a local node with `go run ./cmd/syncem serve`. List its flags with `go run ./cmd/syncem serve --help`. For plain HTTP restrictions and relay setup, see [Connections and encryption](docs/design.md#connections-and-encryption).
- `go run ./tools/readme-assets` regenerates the README's demo GIF and screenshots in `docs/assets` from two real nodes. It needs `google-chrome`.
- The [release workflow](.github/workflows/release.yml) builds releases and generates notes on `v*` tags. Leave release notes to the workflow.

## Architecture

- `cmd/syncem/main.go` dispatches `serve`, `relay`, and the client CLI in `internal/cli`. No package imports `cmd`. The standalone HTTP client in `internal/client` must not import `internal/files`, `internal/auth`, or `internal/server`.
- `internal/app` wires up a node. In integration tests, `internal/apptest` starts real nodes with `apptest.Start`; use `apptest.WaitFor` for policy propagation.
- `internal/control` owns accounts, sessions, and grants. `internal/cluster` handles member joins and policy polling; `internal/node` applies member relay names. See [Nodes and the policy feed](docs/design.md#nodes-and-the-policy-feed) and [Relay](docs/design.md#relay) for relay pairing on join and hostname assignment.
- `internal/auth` authenticates requests, `internal/token` signs and verifies tokens, and `internal/policy` checks grants and token scopes. `internal/manage` handles account and admin APIs, including agent tokens with multiple scopes. See [Sessions and tokens](docs/design.md#sessions-and-tokens).
- `internal/files` handles file APIs; `internal/dav` handles drive mounts. `internal/links` handles the public download route `/__syncem/s/` and link storage on the node that owns the item. See [Public links](docs/design.md#public-links).
- `internal/server` routes HTTP requests. For reachability, start with `internal/transport` for listeners and tunnel lifecycle, `internal/tailnet` for Tailscale detection, or `internal/relay` for TLS forwarding.
- `syncem axi` accepts JSON requests and returns JSON responses. See [docs/axi.md](docs/axi.md) and the agent skill at [skills/syncem/SKILL.md](skills/syncem/SKILL.md).

## Web UI

- `web/` embeds plain HTML, CSS, and JS with `go:embed`; there is no build step. Start with `web/ui/index.js` for files, `web/ui/manage.js` for account and admin pages, `web/ui/access.js` for Access status tiles and guided relay setup, and `web/ui/paths.js` for address probing and login handoff.
- Put UI strings in `web/ui/catalog.json` with the same keys in every language. Use `web.T(lang, key)` in Go and `i18n(key, params)` in JS. Escape interpolated values at the call site when writing HTML; `i18n` does not escape them. Files and Manage take the language from the user's Account choice, then the `syncem_lang` cookie, then `Accept-Language`; the other pages start from the cookie. See [Translations](docs/design.md#translations).
- Keep core CSS in the `syncem` layer and use `web/ui/tokens.css`. Check UI changes in Notebook, Pixel Paper, and Arcade. See [themes/template/README.md](themes/template/README.md) for the theme format.
- Load scripts and styles from same-origin files to comply with the page's Content Security Policy.
