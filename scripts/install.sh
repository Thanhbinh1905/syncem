#!/bin/sh
# Install syncem and run guided setup.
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
# --yes         skip setup confirmation
# --binary F    install file F instead of downloading the latest release
# --root DIR    folder to share (default ~/syncem); also changes an existing install
# --port N      plain HTTP port for this machine and Tailscale (default 7460); also changes an existing install
# --no-service  install the binary only
set -eu

REPO="Thanhbinh1905/syncem"
RELEASE_KEY='RWSVck5WdCvdctKO26cL7/+b18+3qZpFuWtMr06DoK0KJ03o1s/ulT53'
MODE=""
BINARY=""
JOIN_SOURCE=""
ROLE=""
RELAY_HOST=""
release_dir=
tag=
tmp=
join_tmp=
trap '[ -z "$tmp" ] || rm -rf "$tmp"; [ -z "$join_tmp" ] || rm -f "$join_tmp"' EXIT

say() { printf '%s\n' "$*"; }
die() { printf 'error: %s\n' "$*" >&2; exit 1; }

left=$#
while [ "$left" -gt 0 ]; do
  case "$1" in
    --user) MODE=user ;;
    --system) MODE=system ;;
    --no-service) MODE=none ;;
    --join-stdin)
      [ -z "$JOIN_SOURCE" ] || die "use only one of --join, --join-file and --join-stdin"
      JOIN_SOURCE=stdin ;;
    --relay|--binary|--role|--service|--join|--join-file|--root|--port|--name|--relay-name|--admin|--admin-password-file|--server)
      [ "$left" -ge 2 ] || die "$1 needs a value"
      case "$1" in
        --relay) MODE=relay; RELAY_HOST=$2 ;;
        --binary) BINARY=$2 ;;
        --service) MODE=$2; case "$MODE" in user|system) : ;; *) die "--service must be user or system" ;; esac ;;
        --role) ROLE=$2; set -- "$@" "$1" "$2" ;;
        --join|--join-file)
          [ -z "$JOIN_SOURCE" ] || die "use only one of --join, --join-file and --join-stdin"
          JOIN_SOURCE=arg
          set -- "$@" "$1" "$2" ;;
        *) set -- "$@" "$1" "$2" ;;
      esac
      shift
      left=$((left - 1)) ;;
    --yes|--plain|--non-interactive|--skip-login) set -- "$@" "$1" ;;
    -h|--help)
      say 'usage: install.sh [--user|--system|--relay HOST|--no-service] [--binary FILE] [setup flags]'
      say 'Pass --join CODE, --join-file FILE, or --join-stdin to join. Run syncem setup --help for all setup flags.'
      exit 0 ;;
    *) die "unknown option: $1" ;;
  esac
  shift
  left=$((left - 1))
done

if [ -n "$JOIN_SOURCE" ]; then
  case "$MODE" in none|relay) die "--join needs a syncem service" ;; esac
fi

existing=
if [ "$MODE" != none ] && [ "$MODE" != relay ]; then
  user_home=$HOME
  sudo_user=${SUDO_USER:-}
  under_sudo=
  if [ -n "$sudo_user" ] && [ "$sudo_user" != root ] && [ "$(id -u)" = 0 ]; then
    under_sudo=yes
    user_home=$(getent passwd "$sudo_user" | awk -F: '{print $6}')
    [ -n "$user_home" ] || die "could not find the home directory for $sudo_user"
  fi
  if [ -f "$user_home/.config/systemd/user/syncem.service" ]; then
    existing=user
  fi
  if [ -f /etc/systemd/system/syncem.service ]; then
    [ -z "$existing" ] || die "both user and system syncem services exist; remove the unused service before rerunning the installer"
    existing=system
    [ "$(id -u)" = 0 ] || die "an existing system service needs root: rerun with sudo"
  fi
  if [ -n "$existing" ]; then
    [ -z "$MODE" ] || [ "$MODE" = "$existing" ] || die "the existing syncem service uses $existing scope; rerun without a scope flag"
    if [ "$existing" = user ] && [ -n "$under_sudo" ]; then
      die "the existing user service belongs to $sudo_user; rerun without sudo"
    fi
    MODE=$existing
  fi
fi
if [ -z "$existing" ] && [ -n "$JOIN_SOURCE" ]; then
  if [ -z "$ROLE" ]; then set -- "$@" --role join; fi
  MODE=${MODE:-user}
fi
if [ -z "$existing" ] && [ "$JOIN_SOURCE" = stdin ]; then
  JOIN=
  IFS= read -r JOIN || [ -n "$JOIN" ] || die "missing join code on stdin"
  [ -n "$JOIN" ] || die "missing join code on stdin"
  join_tmp=$(mktemp)
  printf '%s\n' "$JOIN" > "$join_tmp"
  set -- --join-file "$join_tmp" "$@"
fi

case "$MODE" in
  system|relay)
    [ "$(id -u)" = 0 ] || die "--$MODE needs root: rerun with sudo"
    BIN_DIR=/usr/local/bin
    CONF_DIR=/etc/syncem
    UNIT_DIR=/etc/systemd/system
    SCOPE=system
    ;;
  *)
    BIN_DIR=$HOME/.local/bin
    CONF_DIR=$HOME/.config/syncem
    UNIT_DIR=$HOME/.config/systemd/user
    SCOPE=user
    ;;
esac

record_install() {
  units=
  if [ -f "$UNIT_DIR/syncem.service" ]; then
    units='"syncem.service"'
  fi
  if [ "$SCOPE" = system ] && [ -f "$UNIT_DIR/syncem-relay.service" ]; then
    units=${units:+$units,}'"syncem-relay.service"'
  fi
  record=$(mktemp "$CONF_DIR/.install.XXXXXX")
  INSTALL_BINARY=$BIN_DIR/syncem INSTALL_VERSION=$installed_version INSTALL_SCOPE=$SCOPE INSTALL_UNITS=$units LC_ALL=C awk '
    function quote(s,    i, c, out) {
      out = "\""
      for (i = 1; i <= length(s); i++) {
        c = substr(s, i, 1)
        if (c == "\"" || c == "\\") out = out "\\" c
        else if (c in controls) out = out controls[c]
        else out = out c
      }
      return out "\""
    }
    BEGIN {
      for (i = 1; i < 32; i++) controls[sprintf("%c", i)] = sprintf("\\u%04x", i)
      printf "{\"binary_path\":%s,\"scope\":%s,\"units\":[%s],\"version\":%s}\n",
        quote(ENVIRON["INSTALL_BINARY"]), quote(ENVIRON["INSTALL_SCOPE"]),
        ENVIRON["INSTALL_UNITS"], quote(ENVIRON["INSTALL_VERSION"])
    }' > "$record"
  mv -f "$record" "$CONF_DIR/install.json"
}

valid_tag() {
  case "$1" in *[!a-zA-Z0-9.+-]*) return 1 ;; esac
  case "$1" in v[0-9]*) return 0 ;; *) return 1 ;; esac
}

release=https://github.com/$REPO/releases
latest_tag() {
  latest=$(curl -fsSL -o /dev/null -w '%{url_effective}' "$release/latest") || die "could not find the latest release"
  resolved=${latest#"$release/tag/"}
  valid_tag "$resolved" || die "invalid latest release URL: $latest"
  printf '%s\n' "$resolved"
}

# The release workflow writes one compact asset per line in this field order.
manifest_asset() {
  LC_ALL=C awk -F '[,:"]+' -v tag="$tag" -v name="$asset" -v os="$os" -v arch="$arch" '
    function reject() { invalid = 1; exit 1 }
    NR == 1 { if ($0 != "{") reject(); next }
    NR == 2 { if ($0 != "\"version\":\"" tag "\",") reject(); next }
    NR == 3 { if ($0 != "\"assets\":[") reject(); next }
    closed == 1 { if ($0 != "}") reject(); closed = 2; next }
    closed == 2 { reject() }
    $0 == "]" { if (!last_asset) reject(); closed = 1; next }
    {
      if (last_asset || $0 !~ /^\{"name":"[a-z0-9_.-]+","os":"[a-z0-9]+","arch":"[a-z0-9]+","size":[1-9][0-9]*,"sha256":"[0-9a-f]+"\},?$/ || length($11) != 64) reject()
      last_asset = $0 !~ /,$/
      if ($3 == name) {
        if (++matches != 1 || $5 != os || $7 != arch) reject()
        size = $9
        digest = $11
      }
    }
    END { if (invalid || closed != 2 || matches != 1) exit 1; print size, digest }
  ' "$1"
}

# 1. Binary
if [ -z "$BINARY" ]; then
  os=$(uname -s | tr '[:upper:]' '[:lower:]')
  case "$(uname -m)" in
    x86_64|amd64) arch=amd64 ;;
    aarch64|arm64) arch=arm64 ;;
    *) die "unsupported CPU $(uname -m)" ;;
  esac
  tag=$(latest_tag)
  asset=syncem_${os}_${arch}.tar.gz
  url=$release/download/$tag
  tmp=$(mktemp -d)
  say "downloading $url/$asset"
  curl -fsSL -o "$tmp/manifest.json" "$url/manifest.json"
  curl -fsSL -o "$tmp/manifest.json.minisig" "$url/manifest.json.minisig"
  if command -v minisign >/dev/null 2>&1; then
    minisign -Vm "$tmp/manifest.json" -x "$tmp/manifest.json.minisig" -P "$RELEASE_KEY" -q || die "release manifest signature verification failed"
  else
    printf '%s\n' 'warning: minisign not found; checking SHA-256 only' >&2
  fi
  metadata=$(manifest_asset "$tmp/manifest.json") || die "invalid release manifest for $tag/$asset"
  read -r size digest <<METADATA
$metadata
METADATA
  curl -fsSL -o "$tmp/$asset" "$url/$asset"
  if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum < "$tmp/$asset")
  else
    actual=$(shasum -a 256 < "$tmp/$asset")
  fi
  [ "${actual%% *}" = "$digest" ] || die "release archive SHA-256 mismatch: $asset"
  [ "$(wc -c < "$tmp/$asset")" -eq "$size" ] || die "release archive size mismatch: $asset"
  release_dir=$tmp/archive
  mkdir "$release_dir"
  tar -xzf "$tmp/$asset" -C "$release_dir"
  BINARY=$release_dir/syncem
fi
[ ! -L "$CONF_DIR" ] || die "$CONF_DIR must not be a symbolic link"
(umask 077; mkdir -p "$CONF_DIR")
chmod 0700 "$CONF_DIR"
(umask 022; mkdir -p "$BIN_DIR")
if [ "$SCOPE" = user ] && [ ! -L "$BIN_DIR" ]; then
  chmod go-w "$BIN_DIR"
fi
install -m 0755 "$BINARY" "$BIN_DIR/syncem"
if [ -n "$tag" ]; then
  installed_version=$tag
else
  version_output=$("$BIN_DIR/syncem" version) || die "could not read the installed syncem version"
  installed_version=${version_output#syncem }
fi
say "installed: $BIN_DIR/syncem (syncem $installed_version)"
if [ "$MODE" = none ]; then
  record_install
  exit 0
fi

fetch_unit() {
  if [ -n "$release_dir" ]; then
    cat "$release_dir/systemd/$1"
    return
  fi
  here=$(cd "$(dirname "$0")" 2>/dev/null && pwd || true)
  if [ -n "$here" ] && [ -f "$here/../deployments/systemd/$1" ]; then
    cat "$here/../deployments/systemd/$1"
  else
    unit_tag=$installed_version
    if ! valid_tag "$unit_tag"; then
      unit_tag=$(latest_tag)
    fi
    curl -fsSL "https://raw.githubusercontent.com/$REPO/$unit_tag/deployments/systemd/$1"
  fi
}

if [ "$MODE" = relay ]; then
  code=/var/lib/syncem-relay/pairing-code
  case "$RELAY_HOST" in ''|*[!a-zA-Z0-9.:-]*) die "--relay HOST needs a public DNS name or IP address" ;; esac
  unit=$(fetch_unit syncem-relay.service)
  printf '%s\n' "$unit" | sed "s|@HOST@|$RELAY_HOST|" > "$UNIT_DIR/syncem-relay.service"
  record_install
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

record_install
if [ -n "$MODE" ]; then
  set -- "$@" --service "$SCOPE"
fi
# A piped installer has its script on stdin. Give setup the terminal instead.
case "$0" in
  sh|bash|dash|/bin/sh|/bin/bash|/bin/dash)
    if [ -t 1 ] && [ ! -t 0 ] && ( : </dev/tty ) 2>/dev/null; then
      "$BIN_DIR/syncem" setup "$@" </dev/tty
      exit
    fi ;;
esac
"$BIN_DIR/syncem" setup "$@"
