#!/bin/sh
# Install syncem and run it as a service.
#
#   curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sh -s -- --user
#
# --user        user service (no root): binary in ~/.local/bin, config in ~/.config/syncem
# --system      system service (root): binary in /usr/local/bin, config in /etc/syncem
# --join CODE   join an existing syncem system with a code from its Machines page
# --relay HOST  install the relay instead (root, on a VPS); HOST is its public name or IP
# --binary F    install file F instead of downloading the latest release
# --root DIR    folder to share (default ~/syncem); also changes an existing install
# --port N      plain HTTP port for this machine and Tailscale (default 7460); also changes an existing install
# --no-service  install the binary only
set -eu

REPO="Thanhbinh1905/syncem"
MODE=""
BINARY=""
SHARE=""
PORT=""
JOIN=""
RELAY_HOST=""

while [ $# -gt 0 ]; do
  case "$1" in
    --user) MODE=user ;;
    --system) MODE=system ;;
    --no-service) MODE=none ;;
    --join) JOIN="$2"; shift ;;
    --relay) MODE=relay; RELAY_HOST="$2"; shift ;;
    --binary) BINARY="$2"; shift ;;
    --root) SHARE="$2"; shift ;;
    --port) PORT="$2"; shift ;;
    -h|--help) echo "usage: install.sh [--user|--system|--relay HOST|--no-service] [--join CODE] [--binary FILE] [--root DIR] [--port N]"; exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done
[ -n "$MODE" ] || MODE=user

say() { printf '%s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

case "$MODE" in
  system|relay)
    [ "$(id -u)" = 0 ] || die "--$MODE needs root: rerun with sudo"
    RUN_USER="${SUDO_USER:-root}"
    RUN_HOME=$(getent passwd "$RUN_USER" | cut -d: -f6)
    BIN_DIR=/usr/local/bin
    CONF_DIR=/etc/syncem
    ENV_FILE=$CONF_DIR/syncem.env
    STATE_DIR=/var/lib/syncem
    RESTART="sudo systemctl restart syncem"
    ;;
  *)
    RUN_USER=$(id -un)
    RUN_HOME=$HOME
    BIN_DIR=$HOME/.local/bin
    CONF_DIR=$HOME/.config/syncem
    ENV_FILE=$CONF_DIR/server.env
    STATE_DIR=$HOME/.local/state/syncem
    RESTART="systemctl --user restart syncem"
    ;;
esac
if [ -n "$SHARE" ]; then
  mkdir -p "$SHARE"
  SHARE=$(cd "$SHARE" && pwd)
fi

# 1. Binary
mkdir -p "$BIN_DIR"
if [ -n "$BINARY" ]; then
  install -m 0755 "$BINARY" "$BIN_DIR/syncem"
else
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) die "unsupported CPU $(uname -m)" ;;
  esac
  url="https://github.com/$REPO/releases/latest/download/syncem_${os}_${arch}.tar.gz"
  tmp=$(mktemp -d)
  trap 'rm -rf "$tmp"' EXIT
  say "downloading $url"
  curl -fsSL "$url" | tar -xz -C "$tmp"
  install -m 0755 "$tmp/syncem" "$BIN_DIR/syncem"
fi
say "installed: $BIN_DIR/syncem ($("$BIN_DIR/syncem" version))"
[ "$MODE" = none ] && exit 0

unit_src="https://raw.githubusercontent.com/$REPO/main/deployments/systemd"
here=$(cd "$(dirname "$0")" 2>/dev/null && pwd || true)
fetch_unit() {
  if [ -n "$here" ] && [ -f "$here/../deployments/systemd/$1" ]; then cat "$here/../deployments/systemd/$1"
  else curl -fsSL "$unit_src/$1"; fi
}

if [ "$MODE" = relay ]; then
  fetch_unit syncem-relay.service | sed "s|@HOST@|$RELAY_HOST|" > /etc/systemd/system/syncem-relay.service
  systemctl daemon-reload
  systemctl enable --now syncem-relay
  systemctl restart syncem-relay
  code=/var/lib/syncem-relay/pairing-code
  i=0
  while [ ! -s "$code" ] && [ $i -lt 20 ]; do sleep 0.5; i=$((i + 1)); done
  [ -s "$code" ] || die "the relay did not start: journalctl -u syncem-relay"
  say "relay: listening on port 443 as $RELAY_HOST"
  say "pairing code (paste it on a machine's Access page, under the relay section):"
  cat "$code"
  exit 0
fi

# 2. Config: keep an existing one. Accounts live in syncem itself, set up in the browser.
# set_var KEY VALUE replaces the line in place (or appends it), keeping the file owner-only.
set_var() {
  tmp_env=$(mktemp "$CONF_DIR/.env.XXXXXX")
  awk -v k="$1" -v v="$2" '
    index($0, k "=") == 1 { print k "=" v; done = 1; next }
    { print }
    END { if (!done) print k "=" v }' "$ENV_FILE" > "$tmp_env"
  chmod 600 "$tmp_env"
  mv "$tmp_env" "$ENV_FILE"
}
del_var() {
  tmp_env=$(mktemp "$CONF_DIR/.env.XXXXXX")
  grep -v "^$1=" "$ENV_FILE" > "$tmp_env" || true
  chmod 600 "$tmp_env"
  mv "$tmp_env" "$ENV_FILE"
}
get_var() { sed -n "s/^$1=//p" "$ENV_FILE"; }

mkdir -p "$CONF_DIR"
if [ ! -f "$ENV_FILE" ]; then
  umask 077
  cat > "$ENV_FILE" <<CONF
# syncem settings. After editing, apply with: $RESTART
# Accounts, machines and HTTPS access are managed in the web page.

# Folder to share
SYNCEM_ROOT=${SHARE:-$RUN_HOME/syncem}

# Plain HTTP address, answered on this machine and over Tailscale only
SYNCEM_ADDR=:${PORT:-7460}
CONF
  umask 022
  say "config: $ENV_FILE"
else
  [ -z "$SHARE" ] || set_var SYNCEM_ROOT "$SHARE"
  [ -z "$PORT" ] || set_var SYNCEM_ADDR ":$PORT"
  say "config: $ENV_FILE (kept${SHARE:+, root updated}${PORT:+, port updated})"
fi
if [ -n "$JOIN" ]; then
  [ ! -f "$STATE_DIR/node.json" ] || die "this machine already belongs to a syncem system; remove it on the Machines page and delete $STATE_DIR before joining another"
  set_var SYNCEM_JOIN "$JOIN"
fi
SHARE=$(get_var SYNCEM_ROOT)
PORT=$(get_var SYNCEM_ADDR | sed 's/.*://')
mkdir -p "$SHARE"
[ "$MODE" = system ] && chown "$RUN_USER" "$SHARE" "$ENV_FILE" && chmod 600 "$ENV_FILE"

# 3. Service
if [ "$MODE" = system ]; then
  fetch_unit syncem.service | sed "s|@USER@|$RUN_USER|; s|@ROOT@|$SHARE|" > /etc/systemd/system/syncem.service
  systemctl daemon-reload
  systemctl enable --now syncem
  systemctl restart syncem
  AS="sudo -u $RUN_USER"
  LOGS="journalctl -u syncem"
else
  mkdir -p "$HOME/.config/systemd/user"
  fetch_unit syncem-user.service > "$HOME/.config/systemd/user/syncem.service"
  systemctl --user daemon-reload
  systemctl --user enable --now syncem
  systemctl --user restart syncem
  if [ "$(loginctl show-user "$RUN_USER" -p Linger --value 2>/dev/null)" != yes ]; then
    say "note: run 'sudo loginctl enable-linger $RUN_USER' so syncem keeps running after you log out"
  fi
  AS=""
  LOGS="journalctl --user -u syncem"
fi

# 4. Wait until it answers, then say what comes next.
i=0
until curl -fsS -o /dev/null "http://127.0.0.1:$PORT/healthz" 2>/dev/null; do
  i=$((i + 1))
  [ $i -lt 40 ] || die "syncem did not start: $LOGS"
  sleep 0.5
done
say "sharing: $SHARE"

if [ -n "$JOIN" ]; then
  i=0
  while [ ! -f "$STATE_DIR/node.json" ] && [ $i -lt 40 ]; do sleep 0.5; i=$((i + 1)); done
  [ -f "$STATE_DIR/node.json" ] || { del_var SYNCEM_JOIN; die "joining failed (a machine that already has accounts cannot join): $LOGS"; }
  del_var SYNCEM_JOIN
  say "joined: this machine now appears on the Machines page of your syncem system"
  exit 0
fi

# An existing install keeps its first admin in the config: log the CLI in with it.
user=$(get_var SYNCEM_USER)
pass=$(get_var SYNCEM_PASSWORD)
if [ -n "$user" ] && [ -n "$pass" ]; then
  if printf '%s\n' "$pass" | $AS "$BIN_DIR/syncem" login "http://127.0.0.1:$PORT" --user "$user" --password-stdin >/dev/null; then
    say "cli: logged in as $user"
  else
    say "cli: login failed, run: syncem login http://127.0.0.1:$PORT --user $user"
  fi
  say "open: http://127.0.0.1:$PORT (user $user)"
  exit 0
fi

if [ -f "$STATE_DIR/setup-code" ]; then
  say "open this on this machine to create the admin account:"
  say "  http://127.0.0.1:$PORT/setup?code=$(cat "$STATE_DIR/setup-code")"
  say "or from another device over Tailscale: http://$(hostname):$PORT/setup"
  say "then log the CLI in: syncem login http://127.0.0.1:$PORT --user <admin>"
else
  say "open: http://127.0.0.1:$PORT"
fi
