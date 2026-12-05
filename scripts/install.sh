#!/bin/sh
# Install syncem and run it as a service.
#
#   curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sh -s -- --user
#
# --user      user service (no root): binary in ~/.local/bin, config in ~/.config/syncem
# --system    system service (root): binary in /usr/local/bin, config in /etc/syncem
# --binary F  install file F instead of downloading the latest release
# --root DIR  folder to share (default ~/syncem)
# --port N    listen port (default 5000)
# --no-service  install the binary only
set -eu

REPO="Thanhbinh1905/syncem"
MODE=""
BINARY=""
SHARE=""
PORT=5000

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
else
  RUN_USER=$(id -un)
  RUN_HOME=$HOME
  BIN_DIR=$HOME/.local/bin
  CONF_DIR=$HOME/.config/syncem
  ENV_FILE=$CONF_DIR/server.env
fi
[ -n "$SHARE" ] || SHARE="$RUN_HOME/syncem"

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
mkdir -p "$CONF_DIR"
if [ ! -f "$ENV_FILE" ]; then
  pass=$(od -An -N18 -tx1 /dev/urandom | tr -d ' \n')
  umask 077
  cat > "$ENV_FILE" <<CONF
SYNCEM_USER=$RUN_USER
SYNCEM_PASSWORD=$pass
SYNCEM_ROOT=$SHARE
SYNCEM_ADDR=:$PORT
# HTTPS URL tailnet browsers are sent to, e.g. https://host.tailnet.ts.net
SYNCEM_PUBLIC_URL=
CONF
  umask 022
  say "config: $ENV_FILE (password generated)"
else
  say "config: $ENV_FILE (kept)"
fi
SHARE=$(sed -n 's/^SYNCEM_ROOT=//p' "$ENV_FILE")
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
pass=$(sed -n 's/^SYNCEM_PASSWORD=//p' "$ENV_FILE")
user=$(sed -n 's/^SYNCEM_USER=//p' "$ENV_FILE")
if printf '%s\n' "$pass" | $LOGIN_AS "$BIN_DIR/syncem" login "http://127.0.0.1:$PORT" --user "$user" --password-stdin >/dev/null; then
  say "cli: logged in as $user"
else
  say "cli: login failed, run: syncem login http://127.0.0.1:$PORT --user $user"
fi

say "sharing: $SHARE"
say "open: http://$(hostname):$PORT  (user $user, password in $ENV_FILE)"
