#!/bin/sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
export work
mkdir -p "$work/bin" "$work/systemd" "$work/relay"
minisign -G -W -p "$work/test.pub" -s "$work/test.key" > /dev/null
test_key=$(tail -n 1 "$work/test.pub")
sed -e "s|^RELEASE_KEY=.*|RELEASE_KEY='$test_key'|" \
    -e "s|/usr/local/bin|$work/bin|g" \
    -e "s|/etc/systemd/system|$work/systemd|g" \
    -e "s|/etc/syncem|$work/etc/syncem|g" \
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
printf '%s\n' "$*" >> "$work/requests"
case "$*" in
  *github.com/Thanhbinh1905/syncem/releases/latest) printf 'https://github.com/Thanhbinh1905/syncem/releases/tag/v9.8.7' ;;
  *github.com/Thanhbinh1905/syncem/releases/download/v9.8.7/*)
    for url do :; done
    cp "$work/release/${url##*/}" "$3" ;;
  *raw.githubusercontent.com/Thanhbinh1905/syncem/v1.2.3/deployments/systemd/syncem-relay.service) printf 'Environment=SYNCEM_RELAY_HOST=@HOST@\n' ;;
  *raw.githubusercontent.com/Thanhbinh1905/syncem/v1.2.3/deployments/systemd/syncem-user.service) printf '[Service]\n' ;;
  *raw.githubusercontent.com/Thanhbinh1905/syncem/v1.2.3/deployments/systemd/syncem.service) printf '[Service]\nUser=@USER@\nReadWritePaths=@ROOT@\n' ;;
  *api.ipify.org*) printf '192.0.2.2\n' ;;
  */healthz) exit 0 ;;
  *) exit 1 ;;
esac
EOF
cat > "$work/bin/systemctl" <<'EOF'
#!/bin/sh
case "$1" in
  restart)
    [ "$2" = syncem-relay ] || exit 0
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
printf '#!/bin/sh\nprintf "syncem v1.2.3\\n"\n' > "$work/source-binary"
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

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
esac
os=$(uname -s | tr '[:upper:]' '[:lower:]')
asset=syncem_${os}_${arch}.tar.gz
mkdir -p "$work/release" "$work/payload/systemd"
printf '#!/bin/sh\necho syncem v9.8.7\n' > "$work/payload/syncem"
printf '[Service]\n# unit from v9.8.7\n' > "$work/payload/systemd/syncem-user.service"
tar -czf "$work/release/$asset" -C "$work/payload" .
digest=$(sha256sum "$work/release/$asset")
size=$(wc -c < "$work/release/$asset")
write_manifest() {
  printf '{\n"version":"%s",\n"assets":[\n' "$1"
  printf '{"name":"%s","os":"%s","arch":"%s","size":%d,"sha256":"%s"},\n' "$asset" "$2" "$3" "$4" "$5"
  printf '%s\n' '{"name":"syncem_windows_amd64.tar.gz","os":"windows","arch":"amd64","size":123,"sha256":"ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"}' ']' '}'
}
write_manifest v9.8.7 "$os" "$arch" "$size" "${digest%% *}" > "$work/release/manifest.json"
minisign -S -s "$work/test.key" -m "$work/release/manifest.json"
HOME=$work/download
: > "$work/requests"
if ! sh -s -- --no-service < "$work/install.sh" > "$work/download-output" 2>&1; then
  printf '%s\n' 'expected the installer to download a pinned, verified release' >&2
  cat "$work/download-output" >&2
  exit 1
fi
grep -Fq '(syncem v9.8.7)' "$work/download-output"
[ -x "$HOME/.local/bin/syncem" ]
[ "$(grep -c '/releases/latest$' "$work/requests")" -eq 1 ]
HOME="$work/service\"home"
sh -s -- --user < "$work/install.sh" > "$work/service-output"
grep -Fxq '# unit from v9.8.7' "$HOME/.config/systemd/user/syncem.service"

mkdir "$work/posix-path"
for tool in sh id uname tr curl cp mktemp minisign sha256sum wc mkdir tar gzip install awk mv rm grep; do
  ln -s "$(command -v "$tool")" "$work/posix-path/$tool"
done
HOME=$work/no-jq
if ! PATH="$work/posix-path" sh -s -- --no-service < "$work/install.sh" > "$work/no-jq-output" 2>&1; then
  printf '%s\n' 'expected a verified install without jq' >&2
  cat "$work/no-jq-output" >&2
  exit 1
fi
[ -x "$HOME/.local/bin/syncem" ]

reject_download() {
  HOME=$work/rejected
  if sh -s -- --no-service < "$work/install.sh" > "$work/rejected-output" 2>&1; then
    printf 'installer accepted a release with %s\n' "$1" >&2
    exit 1
  fi
  grep -Fq "$1" "$work/rejected-output"
  [ ! -e "$HOME/.local/bin/syncem" ]
}
cp "$work/release/manifest.json.minisig" "$work/good-signature"
printf 'bad signature\n' > "$work/release/manifest.json.minisig"
reject_download 'signature verification failed'
cp "$work/release/manifest.json" "$work/good-manifest"
check_manifest() {
  expected=$1
  shift
  write_manifest "$@" > "$work/release/manifest.json"
  minisign -S -s "$work/test.key" -m "$work/release/manifest.json"
  reject_download "$expected"
}
check_manifest 'invalid release manifest' v9.8.8 "$os" "$arch" "$size" "${digest%% *}"
check_manifest 'invalid release manifest' v9.8.7 wrongos "$arch" "$size" "${digest%% *}"
check_manifest 'invalid release manifest' v9.8.7 "$os" wrongarch "$size" "${digest%% *}"
check_manifest 'invalid release manifest' v9.8.7 "$os" "$arch" "$size" 'bad-digest'
check_manifest 'archive size mismatch' v9.8.7 "$os" "$arch" "$((size + 1))" "${digest%% *}"
sed "s/\"name\":\"$asset\"/\"name\":\"other.tar.gz\"/" "$work/good-manifest" > "$work/release/manifest.json"
minisign -S -s "$work/test.key" -m "$work/release/manifest.json"
reject_download 'invalid release manifest'
mv "$work/good-manifest" "$work/release/manifest.json"
mv "$work/good-signature" "$work/release/manifest.json.minisig"
printf '#!/bin/sh\necho tampered\n' > "$work/payload/syncem"
tar -czf "$work/release/$asset" -C "$work/payload" .
reject_download 'SHA-256 mismatch'

rm "$work/posix-path/minisign"
PATH="$work/posix-path" reject_download 'SHA-256 mismatch'
grep -Fq 'minisign not found; checking SHA-256 only' "$work/rejected-output"

check_owner() {
  jq -e --arg binary "$2" --arg scope "$3" --argjson units "$4" --arg version "$5" \
    '. == {binary_path: $binary, scope: $scope, units: $units, version: $version}' "$1" > /dev/null
}
check_owner "$work/etc/syncem/install.json" "$work/bin/syncem" system '["syncem-relay.service"]' v1.2.3
check_owner "$work/member/.config/syncem/install.json" "$work/member/.local/bin/syncem" user '["syncem.service"]' v1.2.3
check_owner "$work/service\"home/.config/syncem/install.json" "$work/service\"home/.local/bin/syncem" user '["syncem.service"]' v9.8.7
check_owner "$work/download/.config/syncem/install.json" "$work/download/.local/bin/syncem" user '[]' v9.8.7
[ "$(stat -c %a "$work/etc/syncem/install.json")" = 600 ]

printf '#!/bin/sh\nexit 0\n' > "$work/bin/chown"
chmod +x "$work/bin/chown"
printf 'SYNCEM_ROOT=%s\nSYNCEM_ADDR=:8460\n' "$work/system-share" > "$work/etc/syncem/syncem.env"
cp "$work/etc/syncem/syncem.env" "$work/old-env"
sh "$work/install.sh" --system --binary "$work/source-binary" > "$work/system-output"
cmp "$work/old-env" "$work/etc/syncem/syncem.env"
check_owner "$work/etc/syncem/install.json" "$work/bin/syncem" system '["syncem.service","syncem-relay.service"]' v1.2.3
