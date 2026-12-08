#!/bin/sh
set -eu

here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
umask 002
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
printf '%s\n' "${TEST_UID:-0}"
EOF
cat > "$work/bin/getent" <<'EOF'
#!/bin/sh
printf '192.0.2.1 STREAM %s\n' "$2"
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
esac
EOF
cat > "$work/source-binary" <<'EOF'
#!/bin/sh
case "$1" in
  version) echo 'syncem v1.2.3' ;;
  setup)
    shift
    printf '%s\n' "$@" > "$work/setup-args"
    if [ "${1:-}" = --join-file ]; then
      cp "$2" "$work/copied-code"
    fi
    ;;
esac
EOF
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

HOME=$work/handoff
sh "$work/install.sh" --user --role host --admin admin --admin-password-file "$work/password" --plain --non-interactive --yes --binary "$work/source-binary" > "$work/handoff-output" 2>&1
for arg in setup --service user --role host --admin admin --admin-password-file "$work/password" --plain --non-interactive --yes; do
  [ "$arg" = setup ] || grep -Fxq -- "$arg" "$work/setup-args"
done

HOME=$work/member
sh -s -- --join test-code --root "$work/shared folder" --port 8460 --name custom-node --relay-name new.example --yes --binary "$work/source-binary" < "$work/install.sh" > "$work/member-output"
printf '%s\n' --join test-code --root "$work/shared folder" --port 8460 --name custom-node --relay-name new.example --yes --role join --service user > "$work/expected"
cmp "$work/expected" "$work/setup-args"

HOME=$work/stdin-member
installer=$(cat "$work/install.sh")
printf '%s\n' 'sj1.stdin-test' | sh -c "$installer" sh --user --join-stdin --yes --binary "$work/source-binary" > "$work/stdin-output"
grep -Fxq 'sj1.stdin-test' "$work/copied-code"
grep -Fxq -- '--service' "$work/setup-args"
if grep -Fq 'sj1.stdin-test' "$work/setup-args"; then
  echo 'installer passed the join code as an argument' >&2
  exit 1
fi

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
esac
os=$(uname -s | tr '[:upper:]' '[:lower:]')
asset=syncem_${os}_${arch}.tar.gz
mkdir -p "$work/release" "$work/payload/systemd"
cp "$work/source-binary" "$work/payload/syncem"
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
printf '%s\n' --service user > "$work/expected"
cmp "$work/expected" "$work/setup-args"

mkdir "$work/posix-path"
for tool in sh id uname tr curl cp mktemp minisign sha256sum wc mkdir chmod tar gzip install awk mv rm grep; do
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
check_owner "$work/member/.config/syncem/install.json" "$work/member/.local/bin/syncem" user '[]' v1.2.3
check_owner "$work/service\"home/.config/syncem/install.json" "$work/service\"home/.local/bin/syncem" user '[]' v9.8.7
check_owner "$work/download/.config/syncem/install.json" "$work/download/.local/bin/syncem" user '[]' v9.8.7
[ "$(stat -c %a "$work/etc/syncem/install.json")" = 600 ]
[ "$(stat -c %a "$work/download/.local/bin")" = 755 ]
[ "$(stat -c %a "$work/download/.config/syncem")" = 700 ] || {
  echo 'installer left a new config directory accessible to group or others' >&2
  exit 1
}

sh "$work/install.sh" --system --binary "$work/source-binary" > "$work/system-output"
printf '%s\n' --service system > "$work/expected"
cmp "$work/expected" "$work/setup-args"
check_owner "$work/etc/syncem/install.json" "$work/bin/syncem" system '["syncem-relay.service"]' v1.2.3

HOME=$work/upgrade-system
printf '[Service]\n' > "$work/systemd/syncem.service"
chmod 0775 "$work/etc/syncem"
if TEST_UID=1000 sh "$work/install.sh" --binary "$work/source-binary" > "$work/upgrade-system-output" 2>&1; then
  echo 'non-root installer accepted a system service' >&2
  exit 1
fi
grep -Fq 'rerun with sudo' "$work/upgrade-system-output"
[ ! -e "$HOME/.local/bin/syncem" ]
if sh "$work/install.sh" --user --binary "$work/source-binary" > "$work/upgrade-system-output" 2>&1; then
  echo 'installer accepted a change from system to user scope' >&2
  exit 1
fi
[ ! -e "$HOME/.local/bin/syncem" ]
sh "$work/install.sh" --binary "$work/source-binary" > "$work/upgrade-system-output"
cmp "$work/expected" "$work/setup-args"
[ "$(stat -c %a "$work/etc/syncem")" = 700 ]
check_owner "$work/etc/syncem/install.json" "$work/bin/syncem" system '["syncem.service","syncem-relay.service"]' v1.2.3

rm "$work/systemd/syncem.service"
HOME=$work/upgrade-user
mkdir -p "$HOME/.config/systemd/user" "$HOME/.config/syncem" "$HOME/.local/bin"
printf '[Service]\n' > "$HOME/.config/systemd/user/syncem.service"
chmod 0775 "$HOME/.config/syncem"
if sh "$work/install.sh" --system --binary "$work/source-binary" > "$work/upgrade-user-output" 2>&1; then
  echo 'installer accepted a change from user to system scope' >&2
  exit 1
fi
sh "$work/install.sh" --binary "$work/source-binary" > "$work/upgrade-user-output"
printf '%s\n' --service user > "$work/expected"
cmp "$work/expected" "$work/setup-args"
[ "$(stat -c %a "$HOME/.config/syncem")" = 700 ]
[ "$(stat -c %a "$HOME/.local/bin")" = 755 ]
check_owner "$HOME/.config/syncem/install.json" "$HOME/.local/bin/syncem" user '["syncem.service"]' v1.2.3
