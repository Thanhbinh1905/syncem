#!/bin/sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export work
mkdir -p "$work/bin" "$work/systemd" "$work/relay"
sed -e "s|/usr/local/bin|$work/bin|g" \
    -e "s|/etc/systemd/system|$work/systemd|g" \
    -e "s|/var/lib/syncem-relay|$work/relay|g" "$here/install.sh" > "$work/install.sh"

cat > "$work/bin/id" <<'EOF'
#!/bin/sh
printf '0\n'
EOF
cat > "$work/bin/getent" <<'EOF'
#!/bin/sh
case "$1" in
  passwd) printf 'root:x:0:0:root:/root:/bin/sh\n' ;;
  *) printf '192.0.2.1 STREAM %s\n' "$2" ;;
esac
EOF
cat > "$work/bin/curl" <<'EOF'
#!/bin/sh
case "$*" in
  *syncem-relay.service) printf 'Environment=SYNCEM_RELAY_HOST=@HOST@\n' ;;
  *syncem-user.service) printf '[Service]\n' ;;
  *api.ipify.org*) printf '192.0.2.2\n' ;;
  */healthz) exit 0 ;;
  *) exit 1 ;;
esac
EOF
cat > "$work/bin/systemctl" <<'EOF'
#!/bin/sh
case "$1" in
  restart)
    if [ -e "$work/relay/pairing-code" ]; then
      echo 'restart began with a stale pairing-code file' >&2
      exit 1
    fi
    (sleep 0.1; sed 's/^Environment=SYNCEM_RELAY_HOST=/pairing-code-for-/' "$work/systemd/syncem-relay.service" > "$work/relay/pairing-code") &
    ;;
  --user)
    if [ "$2" = restart ]; then
      state=$HOME/.local/state/syncem
      mkdir -p "$state"
      cp "$HOME/.config/syncem/server.env" "$work/member-env"
      printf '{}\n' > "$state/node.json"
      printf '{\n  "relay_note": "Relay claim skipped: point DNS for new.example to relay.example"\n}\n' > "$state/access.json"
    fi
    ;;
esac
EOF
printf '#!/bin/sh\nprintf "syncem test\\n"\n' > "$work/source-binary"
chmod +x "$work/bin/id" "$work/bin/getent" "$work/bin/curl" "$work/bin/systemctl"
PATH="$work/bin:$PATH"
export PATH

sh "$work/install.sh" --relay old.example --binary "$work/source-binary" > "$work/first" 2> "$work/warnings"
grep -qx 'pairing-code-for-old.example' "$work/first"
sh "$work/install.sh" --relay new.example --binary "$work/source-binary" > "$work/second" 2> "$work/warnings"
grep -qx 'pairing-code-for-new.example' "$work/second"
if grep -q 'pairing-code-for-old.example' "$work/second"; then
  echo 'reinstall printed the old pairing code' >&2
  exit 1
fi
grep -q 'warning: new.example' "$work/warnings"

cat > "$work/bin/hostname" <<'EOF'
#!/bin/sh
printf '%s\n' '---StackWatch_Lab.example--'
EOF
cat > "$work/bin/loginctl" <<'EOF'
#!/bin/sh
printf 'yes\n'
EOF
chmod +x "$work/bin/hostname" "$work/bin/loginctl"
HOME=$work/member
export HOME
sh -s -- --join test-code --root "$work/shared folder" --relay-name new.example --yes --binary "$work/source-binary" < "$work/install.sh" > "$work/member-output"
grep -Fxq 'SYNCEM_NAME=stackwatch-lab-example' "$work/member-env"
grep -Fxq "SYNCEM_ROOT=$work/shared folder" "$work/member-env"
grep -Fxq 'SYNCEM_RELAY_NAME=new.example' "$work/member-env"
grep -Fq 'Relay claim skipped: point DNS for new.example to relay.example' "$work/member-output"

HOME=$work/interactive-member
printf 'My-Node\n%s\n' "$work/prompted folder" > "$work/tty-in"
sed -e "s|</dev/tty|<\"$work/tty-in\"|g" -e "s|>/dev/tty|>\"$work/tty-out\"|g" "$work/install.sh" |
  sh -s -- --join test-code --binary "$work/source-binary" > "$work/member-output"
grep -Fq 'Machine name [stackwatch-lab-example]:' "$work/tty-out"
grep -Fq "Shared folder [$HOME/syncem]:" "$work/tty-out"
grep -Fxq 'SYNCEM_NAME=My-Node' "$work/member-env"
grep -Fxq "SYNCEM_ROOT=$work/prompted folder" "$work/member-env"

HOME=$work/stdin-member
installer=$(cat "$work/install.sh")
printf '%s\n' 'sj1.stdin-test' | sh -c "$installer" sh --user --join-stdin --yes --binary "$work/source-binary" > "$work/stdin-output"
grep -Fxq 'SYNCEM_JOIN=sj1.stdin-test' "$work/member-env"
if grep -q 'SYNCEM_JOIN=' "$HOME/.config/syncem/server.env"; then
  echo 'installer kept the one-use code after joining' >&2
  exit 1
fi
