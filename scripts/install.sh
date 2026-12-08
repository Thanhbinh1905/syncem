#!/bin/sh
# Install syncem and run it as a service.
#
#   curl -fsSL https://raw.githubusercontent.com/Thanhbinh1905/syncem/main/scripts/install.sh | sh -s -- --user
#
# --user        user service (no root): binary in ~/.local/bin, config in ~/.config/syncem
# --system      system service (root): binary in /usr/local/bin, config in /etc/syncem
# --join CODE   join an existing syncem system with a code from its Machines page
# --join-stdin  read the join code from stdin instead of argv
# --relay HOST  install the relay instead (root, on a VPS); HOST is its public name or IP
# --name NAME   name this machine when joining
# --relay-name HOST  override the relay name when joining
# --yes         accept join defaults without prompts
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
JOIN_STDIN=0
RELAY_HOST=""
NODE_NAME=""
RELAY_NAME=""
YES=0

while [ $# -gt 0 ]; do
  case "$1" in
    --user) MODE=user ;;
    --system) MODE=system ;;
    --no-service) MODE=none ;;
    --join) JOIN="$2"; shift ;;
    --join-stdin) JOIN_STDIN=1 ;;
    --relay) MODE=relay; RELAY_HOST="$2"; shift ;;
    --binary) BINARY="$2"; shift ;;
    --root) SHARE="$2"; shift ;;
    --port) PORT="$2"; shift ;;
    --name) NODE_NAME="$2"; shift ;;
    --relay-name) RELAY_NAME="$2"; shift ;;
    --yes) YES=1 ;;
    -h|--help)
      printf '%s\n' 'usage: install.sh [--user|--system|--relay HOST|--no-service] [(--join CODE|--join-stdin) [--name NAME] [--relay-name HOST] [--yes]] [--binary FILE] [--root DIR] [--port N]' \
        'HOST is the public name or IP of the relay. Nodes dial the HOST written into its pairing code.' \
        'Reread the pairing code with: sudo cat /var/lib/syncem-relay/pairing-code' \
        'With --join, --yes accepts the defaults without prompting.'
      exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done
[ -n "$MODE" ] || MODE=user

say() { printf '%s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

if [ "$JOIN_STDIN" -eq 1 ]; then
  [ -z "$JOIN" ] || die "use either --join or --join-stdin"
  IFS= read -r JOIN || [ -n "$JOIN" ] || die "missing join code on stdin"
  [ -n "$JOIN" ] || die "missing join code on stdin"
fi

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
sanitize_name() {
  printf '%s' "$1" | LC_ALL=C tr '[:upper:]' '[:lower:]' | LC_ALL=C tr -cs 'a-z0-9-' '-' | sed 's/^-*//' | cut -c1-63 | sed 's/-*$//'
}

if [ -n "$JOIN" ]; then
  [ "$MODE" != none ] && [ "$MODE" != relay ] || die "--join needs a syncem service"
  case "$JOIN" in *[!a-zA-Z0-9._-]*) die "invalid join code" ;; esac
  case "$RELAY_NAME" in *[!a-zA-Z0-9.-]*) die "--relay-name needs a DNS hostname" ;; esac
  [ ! -f "$STATE_DIR/node.json" ] || die "this machine already belongs to a syncem system; remove it on the Machines page and delete $STATE_DIR before joining another"
  default_name=$(sanitize_name "$(hostname)")
  default_name=${default_name:-node}
  default_root=$RUN_HOME/syncem
  if [ -f "$ENV_FILE" ]; then
    saved_root=$(sed -n 's/^SYNCEM_ROOT=//p' "$ENV_FILE")
    default_root=${saved_root:-$default_root}
  fi
  if [ "$YES" -eq 0 ] && ( : </dev/tty ) 2>/dev/null; then
    {
      if [ -z "$NODE_NAME" ]; then
        printf 'Machine name [%s]: ' "$default_name"
        IFS= read -r NODE_NAME || true
      fi
      if [ -z "$SHARE" ]; then
        printf 'Shared folder [%s]: ' "$default_root"
        IFS= read -r SHARE || true
      fi
    } </dev/tty >/dev/tty
  fi
  NODE_NAME=${NODE_NAME:-$default_name}
  SHARE=${SHARE:-$default_root}
  case "$NODE_NAME" in -*|*-|*[!a-zA-Z0-9-]*) die "machine name must be a DNS label using letters, digits and interior hyphens" ;; esac
  [ ${#NODE_NAME} -le 63 ] || die "machine name must be at most 63 characters"
fi
if [ -n "$SHARE" ]; then
  case "$SHARE" in \~/*) SHARE=$RUN_HOME/${SHARE#\~/} ;; esac
  case "$SHARE" in
    *'
'*) die "the shared folder cannot contain a newline" ;;
    /*) ;;
    *) SHARE=$PWD/$SHARE ;;
  esac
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
  code=/var/lib/syncem-relay/pairing-code
  case "$RELAY_HOST" in ''|*[!a-zA-Z0-9.:-]*) die "--relay HOST needs a public DNS name or IP address" ;; esac
  fetch_unit syncem-relay.service | sed "s|@HOST@|$RELAY_HOST|" > /etc/systemd/system/syncem-relay.service
  systemctl daemon-reload
  systemctl enable syncem-relay
  systemctl stop syncem-relay
  rm -f "$code"
  systemctl restart syncem-relay
  i=0
  while [ ! -s "$code" ] && [ $i -lt 20 ]; do sleep 0.5; i=$((i + 1)); done
  [ -s "$code" ] || die "the relay did not start: journalctl -u syncem-relay"
  say "relay: listening on port 443 as $RELAY_HOST"
  host_ips=$(getent ahosts "$RELAY_HOST" 2>/dev/null | awk '{print $1}' | sort -u)
  public_ip=$(curl -4fsS --max-time 3 https://api.ipify.org 2>/dev/null || true)
  if [ -z "$public_ip" ] || ! printf '%s\n' "$host_ips" | grep -Fxq "$public_ip"; then
    public_ipv6=$(curl -6fsS --max-time 3 https://api6.ipify.org 2>/dev/null || true)
    if [ -z "$public_ipv6" ] || ! printf '%s\n' "$host_ips" | grep -Fxq "$public_ipv6"; then
      if [ -n "$public_ip$public_ipv6" ]; then
        say "warning: $RELAY_HOST does not resolve to this machine's public IP ($public_ip${public_ipv6:+ $public_ipv6})" >&2
      else
        say "warning: could not verify that $RELAY_HOST resolves to this machine's public IP" >&2
      fi
    fi
  fi
  say "pairing code (paste it on a machine's Access page, under the relay section):"
  cat "$code"
  exit 0
fi

# 2. Config: keep an existing one. Accounts live in syncem itself, set up in the browser.
# set_var KEY VALUE replaces the line in place (or appends it), keeping the file owner-only.
set_var() {
  tmp_env=$(mktemp "$CONF_DIR/.env.XXXXXX")
  SYNCEM_INSTALL_VALUE=$2 awk -v k="$1" '
    BEGIN { v = ENVIRON["SYNCEM_INSTALL_VALUE"] }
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
clear_join() {
  del_var SYNCEM_JOIN
  del_var SYNCEM_NAME
  del_var SYNCEM_RELAY_NAME
}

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
  set_var SYNCEM_NAME "$NODE_NAME"
  set_var SYNCEM_RELAY_NAME "$RELAY_NAME"
  set_var SYNCEM_JOIN "$JOIN"
fi
SHARE=$(get_var SYNCEM_ROOT)
PORT=$(get_var SYNCEM_ADDR | sed 's/.*://')
mkdir -p "$SHARE"
[ "$MODE" = system ] && chown "$RUN_USER" "$SHARE" "$ENV_FILE" && chmod 600 "$ENV_FILE"

# 3. Service
if [ "$MODE" = system ]; then
  unit_root=$(printf '%s' "$SHARE" | sed 's/[%]/%%/g; s/[\\"]/\\&/g; s/[\\&|]/\\&/g')
  fetch_unit syncem.service | sed "s|@USER@|$RUN_USER|; s|@ROOT@|\"$unit_root\"|" > /etc/systemd/system/syncem.service
  systemctl daemon-reload
  systemctl enable syncem
  systemctl restart syncem
  AS="sudo -u $RUN_USER"
  LOGS="journalctl -u syncem"
else
  mkdir -p "$HOME/.config/systemd/user"
  fetch_unit syncem-user.service > "$HOME/.config/systemd/user/syncem.service"
  systemctl --user daemon-reload
  systemctl --user enable syncem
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
  if [ $i -ge 40 ]; then
    [ -z "$JOIN" ] || clear_join
    die "syncem did not start: $LOGS"
  fi
  sleep 0.5
done
say "sharing: $SHARE"

if [ -n "$JOIN" ]; then
  i=0
  while [ ! -f "$STATE_DIR/node.json" ] && [ $i -lt 40 ]; do sleep 0.5; i=$((i + 1)); done
  clear_join
  [ -f "$STATE_DIR/node.json" ] || die "joining failed: $LOGS"
  say "joined: this machine now appears on the Machines page of your syncem system"
  relay_note=$(sed -n 's/.*"relay_note":[[:space:]]*"\([^"]*\)".*/\1/p' "$STATE_DIR/access.json" 2>/dev/null || true)
  [ -z "$relay_note" ] || say "$relay_note"
  relay_host=$(sed -n 's/.*"relay_host":[[:space:]]*"\([^"]*\)".*/\1/p' "$STATE_DIR/access.json" 2>/dev/null || true)
  [ -z "$relay_host" ] || say "public address: https://$relay_host"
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
