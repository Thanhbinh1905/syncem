<h1 align="center">syncem</h1>

<p align="center">
  <a href="https://github.com/Thanhbinh1905/syncem/blob/main/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/Thanhbinh1905/syncem?style=flat-square" alt="Go version"></a>
  <a href="https://github.com/Thanhbinh1905/syncem/releases"><img src="https://img.shields.io/github/v/release/Thanhbinh1905/syncem?style=flat-square" alt="Latest release"></a>
  <a href="https://github.com/Thanhbinh1905/syncem/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Thanhbinh1905/syncem/ci.yml?branch=main&amp;label=CI&amp;style=flat-square" alt="CI status"></a>
  <a href="https://github.com/Thanhbinh1905/syncem/stargazers"><img src="https://img.shields.io/github/stars/Thanhbinh1905/syncem?style=flat-square" alt="GitHub stars"></a>
  <a href="https://github.com/Thanhbinh1905/syncem/blob/main/LICENSE"><img src="https://img.shields.io/github/license/Thanhbinh1905/syncem?style=flat-square" alt="MIT license"></a>
</p>

<p align="center">Drop files between your devices.</p>

<p align="center"><img src="docs/assets/banner.png" alt="syncem: drop files between your devices" width="840"></p>

Keep your files on your own machines and open them from your other devices: in a browser, as a mounted WebDAV drive, or with the CLI for scripts and AI agents. Each machine serves its own drive; one of them holds the accounts, so you can invite family and friends to the folders you choose.

## Install

Install Minisign to verify the release signature.

```sh
curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sh -s -- --user
```

Choose **Host** to share a folder and create the first admin, **Join** to add this machine to an existing cluster, or **CLI only** to sign in without running a server. On Host, setup signs the CLI in as the new admin and prints the web address.

| Option | Default |
| --- | --- |
| `--root DIR` folder to share | `~/syncem` |
| `--port N` plain HTTP port for this machine and Tailscale | `7460` |
| `--join CODE` join an existing system (code from Machines → Add machine) | |
| `--system` system service instead of a user service (needs sudo) | |

For an unattended host install, pass `--role host --user --admin NAME --admin-password-file FILE --yes`. The password file should be readable only by you. Use `syncem setup --help` for all options, including `--plain` for line-by-line prompts.

Docker: `docker compose -f deployments/compose.yaml up -d`, then take the setup code from `docker logs syncem`.

## In the web page

| Page | What you do there |
| --- | --- |
| Account | Change your password, sign devices out, make a token for an agent or for mounting a drive, pick a theme |
| Links | See and revoke public links: a file or folder anyone can download without an account, created from the file's menu |
| Users | Invite people by link, choose which folders on which machine they see, read or write, with a size limit |
| Machines | A diagram of the machines and their relays; add one with a join code, open one for its addresses, remove one |
| Access | Name this machine and choose how it is reached: Tailscale, your own domain, a relay |

## Reaching a machine

The browser measures every address a machine has and moves to one that is clearly faster, unless an upload or download is running; the CLI uses the first address that answers. The ways in from other devices are encrypted:

- **Tailscale**: run `tailscale serve --bg 7460` (the port in `SYNCEM_ADDR`: 7460 on new installs, 5000 on older ones; with Docker, the published host port); syncem notices within a minute. Funnel opens it to anyone: it makes every path on its port public, so the Access page gives a command for a port that serves syncem alone.
- **Your own domain**: point its DNS at the machine, forward the port, and enter it on the Access page. syncem gets a Let's Encrypt certificate.
- **Relay**: if the machine cannot open a port, install a relay on a VPS and paste the pairing code on the control's Access page.

  ```sh
  curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sudo sh -s -- --relay vps.example.com
  ```

  The installer prints a fresh pairing code. To read it again, run `sudo cat /var/lib/syncem-relay/pairing-code` on the relay.

A node that joins the control inherits its relay, including the pairing secret. For example, if the control uses `pc.example.com`, the machine `laptop` claims `laptop.example.com`. Point each member's DNS record or a matching wildcard at the relay. If DNS does not match, the node skips the claim and names the record to fix on Access and in the installer output.

Run `install.sh --join CODE` or paste a code or link into `syncem setup`. Setup shows whether the machine joined and whether a remote address responded. For unattended installs, pass `--user --yes` and optionally override the defaults with `--name NAME`, `--root DIR`, or `--relay-name HOST`.

Plain HTTP is only answered on the machine itself and over Tailscale. Behind your own TLS proxy, set `SYNCEM_ALLOW_HTTP=1`.

## Mount a drive

Account → Mount a drive gives a WebDAV address, user name and token for Finder (⌘K), Windows "Map network drive", iOS Files or a Linux file manager. Permissions and size limits apply as in the browser.

## CLI

```sh
syncem login https://pc.tailnet.ts.net
syncem push report.pdf --to inbox
syncem ls laptop:/Photos
syncem pull inbox/IMG_0042.HEIC -o ~/Downloads
syncem nodes
syncem share inbox/report.pdf --expires 1d --limit 3
```

`syncem login` revokes the token it replaces in the same config file. New tokens are named `CLI · <hostname>` unless you pass `--name`.

A path may start with a machine name (`laptop:/Photos`), or pass `--node laptop`. Without one, the command runs on the machine you logged in to.

Open the sign-in URL printed by `syncem login` and approve the code from your terminal. You can also pass the Connect link from Account. Use `syncem login <url> --with-token` to read an existing token from stdin or `syncem logout` to revoke the saved token.

For AI agents: a JSON interface ([docs/axi.md](docs/axi.md)) and a Claude Code skill (`ln -s "$PWD/skills/syncem" ~/.claude/skills/syncem`). Make the agent its own token on the Account page and pass it as `SYNCEM_SERVER` and `SYNCEM_TOKEN`.

## Settings

The config file is `~/.config/syncem/server.env` (`/etc/syncem/syncem.env` with `--system`). Restart after editing: `systemctl --user restart syncem`.

| Setting | What it does |
| --- | --- |
| `SYNCEM_ROOT` | Folder to share |
| `SYNCEM_ADDR` | Plain HTTP listen address, default `127.0.0.1:7460` |
| `SYNCEM_ADVERTISE` | Extra addresses of this machine, comma separated |
| `SYNCEM_ALLOW_HTTP` | `1` to answer plain HTTP from anywhere, behind your own TLS proxy |
| `SYNCEM_USER`, `SYNCEM_PASSWORD` | Create the first admin without the setup page (used once) |

How it works: [docs/design.md](docs/design.md).

## License

MIT

## Themes

Each person picks a theme on **Account → Theme**. To add one, an admin chooses **Install from GitHub** and enters its repository as `owner/repo`. To make your own, start from [themes/template](themes/template).

| Theme | Author |
| --- | --- |
| [Notebook](themes/notebook) | built-in |
| [Pixel Paper](themes/pixel-paper) | built-in |
| [Arcade](themes/arcade) | built-in |
