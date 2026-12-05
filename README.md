<p align="center"><img src="docs/assets/banner.png" alt="syncem: drop files between your devices" width="840"></p>

# syncem

A file drop between your own devices. One machine shares a folder; every other device opens it in a browser, with no app to install or keep running. Drop files in from a phone, download them on the laptop, or the other way round. Scripts and AI agents use the same folder through the CLI.

- One static binary: the server, the web UI and the client CLI.
- Web UI built for phones: upload from the camera roll, save to Photos through the share sheet, swipe through images.
- Login page with a 30-day "remember me" cookie, brute-force lockout, long-lived tokens for the CLI.
- Agent-friendly CLI: compact output with next-step hints, `--json`, exit codes, and a JSON-over-stdin [axi interface](docs/axi.md).

## Install

Linux or macOS, as a user service (no root):

```sh
curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sh -s -- --user
```

It installs `~/.local/bin/syncem`, shares `~/syncem`, writes a generated password to `~/.config/syncem/server.env`, starts a systemd user service on port 5000 and logs the CLI in. Use `--system` (with sudo) for a system service, `--root DIR` and `--port N` to choose the shared folder and port (rerunning with them changes an existing install), or `--no-service` for the binary alone. Release archives are on the [releases page](https://github.com/Thanhbinh1905/syncem/releases).

With Docker:

```sh
SYNCEM_USER=me SYNCEM_PASSWORD=secret docker compose -f deployments/compose.yaml up -d
```

## Configuration

`syncem serve` reads flags or environment variables:

| Variable | Flag | Default |
| --- | --- | --- |
| `SYNCEM_ROOT` | `--root` | `~/syncem` |
| `SYNCEM_ADDR` | `--addr` | `:5000` |
| `SYNCEM_USER`, `SYNCEM_PASSWORD` (or `SYNCEM_PASSWORD_FILE`) | `--user`, `--password-file` | required, unless `--no-auth` |
| `SYNCEM_PUBLIC_URL` | `--public-url` | none |
| `SYNCEM_STATE_DIR` | `--state-dir` | `$STATE_DIRECTORY` or `~/.local/state/syncem` |
| `SYNCEM_SECRET` | | generated into the state dir |

Deleting the `secret` file in the state dir signs every browser out and revokes every CLI token.

### HTTPS with Tailscale

iOS only offers "Save to Photos" on HTTPS pages. On a tailnet:

```sh
tailscale serve --bg 5000
```

Then set `SYNCEM_PUBLIC_URL=https://<host>.<tailnet>.ts.net`; browsers that reach the server over plain HTTP through the tailnet are sent there.

## CLI

```sh
syncem login https://host.tailnet.ts.net --user me
syncem push report.pdf photos/ --to inbox
echo "hello" | syncem push - --name note.txt
syncem ls                  # newest first
syncem pull inbox/IMG_0042.HEIC -o ~/Downloads
syncem rm inbox/old.zip
syncem --help
```

`SYNCEM_SERVER` and `SYNCEM_TOKEN` override the saved login. Exit codes: 0 ok, 1 error, 2 usage, 3 not logged in, 4 not found.

### Agents

[`skills/syncem/SKILL.md`](skills/syncem/SKILL.md) teaches Claude Code (and agents that read the same skill format) when and how to use syncem. Install it with:

```sh
ln -s "$PWD/skills/syncem" ~/.claude/skills/syncem
```

## Development

```sh
go test -race ./...
golangci-lint run
go run ./cmd/syncem serve --root /tmp/drop --user me --password-file <(echo pw)
```

The UI lives in `web/ui` and is embedded into the binary. The bundled Patrick Hand font is under the SIL Open Font License (`web/ui/fonts/OFL.txt`).

## License

MIT
