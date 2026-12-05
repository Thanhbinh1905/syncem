#!/bin/sh
# Install syncem and run it as a service.
#
#   curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sh -s -- --user
#
# --user      user service (no root): binary in ~/.local/bin, config in ~/.config/syncem
# --system    system service (root): binary in /usr/local/bin, config in /etc/syncem
# --binary F  install file F instead of downloading the latest release
# --root DIR  folder to share (default ~/syncem); also changes an existing install
# --port N    listen port (default 5000); also changes an existing install
# --no-service  install the binary only
set -eu

REPO="Thanhbinh1905/syncem"
MODE=""
BINARY=""
SHARE=""
PORT=""

while [ $# -gt 0 ]; do
  case "$1" in
    --user) MODE=user ;;
    --system) MODE=system ;;
    --no-service) MODE=none ;;
    --binary) BINARY="$2"; shift ;;
    --root) SHARE="$2"; shift ;;
    --port) PORT="$2"; shift ;;
    -h|--help) echo "usage: install.sh [--user|--system|--no-service] [--binary FILE] [--root DIR] [--port N]"; exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done
[ -n "$MODE" ] || MODE=user

say() { printf '%s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

if [ "$MODE" = system ]; then
  [ "$(id -u)" = 0 ] || die "--system needs root: rerun with sudo"
  RUN_USER="${SUDO_USER:-root}"
  RUN_HOME=$(getent passwd "$RUN_USER" | cut -d: -f6)
  BIN_DIR=/usr/local/bin
  CONF_DIR=/etc/syncem
  ENV_FILE=$CONF_DIR/syncem.env
  RESTART="sudo systemctl restart syncem"
else
  RUN_USER=$(id -un)
  RUN_HOME=$HOME
  BIN_DIR=$HOME/.local/bin
  CONF_DIR=$HOME/.config/syncem
  ENV_FILE=$CONF_DIR/server.env
  RESTART="systemctl --user restart syncem"
fi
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

# 2. Config: keep an existing one, otherwise generate a password.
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
get_var() { sed -n "s/^$1=//p" "$ENV_FILE"; }

mkdir -p "$CONF_DIR"
if [ ! -f "$ENV_FILE" ]; then
  pass=$(od -An -N18 -tx1 /dev/urandom | tr -d ' \n')
  umask 077
  cat > "$ENV_FILE" <<CONF
# syncem settings. After editing, apply with: $RESTART

# Login for the web page and for \`syncem login\`. A new password signs out every device.
SYNCEM_USER=$RUN_USER
SYNCEM_PASSWORD=$pass

# Folder to share
SYNCEM_ROOT=${SHARE:-$RUN_HOME/syncem}

# Listen address
SYNCEM_ADDR=:${PORT:-5000}

# HTTPS address phones are sent to, e.g. https://host.tailnet.ts.net (empty: off)
SYNCEM_PUBLIC_URL=
CONF
  umask 022
  say "config: $ENV_FILE (password generated)"
else
  [ -z "$SHARE" ] || set_var SYNCEM_ROOT "$SHARE"
  [ -z "$PORT" ] || set_var SYNCEM_ADDR ":$PORT"
  say "config: $ENV_FILE (kept${SHARE:+, root updated}${PORT:+, port updated})"
fi
SHARE=$(get_var SYNCEM_ROOT)
PORT=$(get_var SYNCEM_ADDR | sed 's/.*://')
mkdir -p "$SHARE"
[ "$MODE" = system ] && chown "$RUN_USER" "$SHARE" "$ENV_FILE" && chmod 600 "$ENV_FILE"

# 3. Service
unit_src="https://raw.githubusercontent.com/$REPO/main/deployments/systemd"
here=$(cd "$(dirname "$0")" 2>/dev/null && pwd || true)
fetch_unit() {
  if [ -n "$here" ] && [ -f "$here/../deployments/systemd/$1" ]; then cat "$here/../deployments/systemd/$1"
  else curl -fsSL "$unit_src/$1"; fi
}
if [ "$MODE" = system ]; then
  fetch_unit syncem.service | sed "s|@USER@|$RUN_USER|; s|@ROOT@|$SHARE|" > /etc/systemd/system/syncem.service
  systemctl daemon-reload
  systemctl enable --now syncem
  systemctl restart syncem
  LOGIN_AS="sudo -u $RUN_USER"
else
  mkdir -p "$HOME/.config/systemd/user"
  fetch_unit syncem-user.service > "$HOME/.config/systemd/user/syncem.service"
  systemctl --user daemon-reload
  systemctl --user enable --now syncem
  systemctl --user restart syncem
  if [ "$(loginctl show-user "$RUN_USER" -p Linger --value 2>/dev/null)" != yes ]; then
    say "note: run 'sudo loginctl enable-linger $RUN_USER' so syncem keeps running after you log out"
  fi
  LOGIN_AS=""
fi

# 4. Log the CLI in on this machine.
sleep 1
pass=$(get_var SYNCEM_PASSWORD)
user=$(get_var SYNCEM_USER)
if printf '%s\n' "$pass" | $LOGIN_AS "$BIN_DIR/syncem" login "http://127.0.0.1:$PORT" --user "$user" --password-stdin >/dev/null; then
  say "cli: logged in as $user"
else
  say "cli: login failed, run: syncem login http://127.0.0.1:$PORT --user $user"
fi

say "sharing: $SHARE"
say "open: http://$(hostname):$PORT  (user $user, password in $ENV_FILE)"
say "settings: edit $ENV_FILE, then run: $RESTART"
