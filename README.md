<p align="center"><img src="docs/assets/banner.png" alt="syncem: drop files between your devices" width="840"></p>

# syncem

Share one folder from your computer and open it in the browser on your phone or any other device. Nothing to install on those devices.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sh -s -- --user
```

At the end it prints the address to open and where the password is.

| Option | Default |
| --- | --- |
| `--root DIR` folder to share | `~/syncem` |
| `--port N` | `5000` |
| `--system` system service instead of a user service (needs sudo) | |

Run the same command again to update, or to change `--root` and `--port`.

Docker: `SYNCEM_USER=me SYNCEM_PASSWORD=secret docker compose -f deployments/compose.yaml up -d`

## Change settings

Edit the config file, then restart:

```sh
nano ~/.config/syncem/server.env
systemctl --user restart syncem
```

With `--system` the file is `/etc/syncem/syncem.env` and the restart is `sudo systemctl restart syncem`.

| Setting | What it does |
| --- | --- |
| `SYNCEM_USER`, `SYNCEM_PASSWORD` | Login |
| `SYNCEM_ROOT` | Folder to share |
| `SYNCEM_ADDR` | Listen address, e.g. `:5000` |
| `SYNCEM_PUBLIC_URL` | HTTPS address phones are sent to (see below) |

A new password does not sign out devices that are already logged in. To sign everyone out, also delete `~/.local/state/syncem/secret` (`/var/lib/syncem/secret` with `--system`) before restarting.

## HTTPS with Tailscale

iPhone only offers "Save to Photos" on HTTPS pages. On a tailnet, run `tailscale serve --bg 5000`, then set `SYNCEM_PUBLIC_URL=https://<host>.<tailnet>.ts.net` and restart.

## CLI

```sh
syncem push report.pdf --to inbox
syncem ls
syncem pull inbox/IMG_0042.HEIC -o ~/Downloads
syncem --help
```

On another machine, log in first: `syncem login https://<host>.<tailnet>.ts.net --user <name>`.

For AI agents: a JSON interface ([docs/axi.md](docs/axi.md)) and a Claude Code skill (`ln -s "$PWD/skills/syncem" ~/.claude/skills/syncem`).

## License

MIT
